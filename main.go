package main

import (
	"errors"
	"flag"
	"fmt"
	"html/template"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	versioncollector "github.com/prometheus/client_golang/prometheus/collectors/version"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/common/version"
)

const exporterName = "bareos_exporter"

var (
	exporterPort     = flag.Int("port", 9625, "Bareos exporter port")
	exporterEndpoint = flag.String("endpoint", "/metrics", "Bareos exporter endpoint")
	databaseURL      = flag.String("dsn", "postgres://bareos", "Bareos catalog PostgreSQL DSN")
	databaseType     = flag.String("dbtype", "pgx", "Deprecated: only PostgreSQL (pgx) is supported")
	jobDiscoveryDays = flag.Int("job-discovery-days", 7, "Number of days in the past that will be searched for jobs")
	logLevel         = flag.String("log-level", "info", "Log level: debug, info, warn or error")
	showVersion      = flag.Bool("version", false, "Print version information and exit")
)

func main() {
	flag.Parse()

	if *showVersion {
		fmt.Println(version.Print(exporterName))
		return
	}

	if err := run(); err != nil {
		slog.Error("exiting", "err", err)
		os.Exit(1)
	}
}

func run() error {
	var level slog.Level
	if err := level.UnmarshalText([]byte(*logLevel)); err != nil {
		return fmt.Errorf("invalid -log-level: %w", err)
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	if err := checkDatabaseType(*databaseType); err != nil {
		return err
	}

	slog.Info("starting "+exporterName, "version", version.Info(), "build_context", version.BuildContext())

	connection, err := GetConnection(*databaseURL, *jobDiscoveryDays)
	if err != nil {
		return err
	}
	defer func() { _ = connection.Close() }()

	prometheus.MustRegister(bareosCollector(connection))
	prometheus.MustRegister(versioncollector.NewCollector(exporterName))

	mux := http.NewServeMux()
	mux.Handle(*exporterEndpoint, promhttp.Handler())
	if *exporterEndpoint != "/" {
		mux.HandleFunc("/", landingPage)
	}

	addr := fmt.Sprintf(":%d", *exporterPort)
	server := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	slog.Info("listening", "address", addr, "endpoint", *exporterEndpoint)
	return server.ListenAndServe()
}

// checkDatabaseType keeps -dbtype pgx working for existing setups.
// Bareos dropped MySQL catalog support, and so did this exporter.
func checkDatabaseType(dbType string) error {
	switch dbType {
	case "pgx", "postgres", "postgresql":
		if isFlagSet("dbtype") {
			slog.Warn("-dbtype is deprecated and ignored: only PostgreSQL is supported")
		}
		return nil
	case "mysql":
		return errors.New("MySQL is no longer supported: Bareos only supports a PostgreSQL catalog")
	default:
		return fmt.Errorf("unknown -dbtype %q: only PostgreSQL is supported", dbType)
	}
}

func isFlagSet(name string) bool {
	set := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == name {
			set = true
		}
	})
	return set
}

var landingTemplate = template.Must(template.New("landing").Parse(`<!DOCTYPE html>
<html>
<head><title>Bareos Exporter</title></head>
<body>
<h1>Bareos Exporter</h1>
<p>Version {{.Version}}</p>
<p><a href="{{.Endpoint}}">Metrics</a></p>
</body>
</html>
`))

func landingPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = landingTemplate.Execute(w, struct{ Version, Endpoint string }{version.Version, *exporterEndpoint})
}

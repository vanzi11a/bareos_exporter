package main

import (
	"reflect"
	"sort"
	"testing"
)

func TestCreateMissingStates(t *testing.T) {
	tests := []struct {
		name string
		have []poolInfoState
		want []poolInfoState
	}{
		{"none", nil, allPoolInfoStates},
		{"all", allPoolInfoStates, nil},
		{
			"some",
			[]poolInfoState{{Prunable: true, Expired: false}, {Prunable: true, Expired: true}},
			[]poolInfoState{{Prunable: false, Expired: false}, {Prunable: false, Expired: true}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := createMissingStates(tt.have); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("createMissingStates() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestFillMissingPoolStates(t *testing.T) {
	got := fillMissingPoolStates([]PoolInfo{
		{Name: "Pool1", Volumes: 2, Bytes: 100, Prunable: false, Expired: true},
		{Name: "Pool2", Volumes: 1, Bytes: 10, Prunable: true, Expired: false},
		{Name: "Pool2", Volumes: 3, Bytes: 30, Prunable: false, Expired: false},
	})
	sort.Slice(got, func(i, j int) bool {
		a, b := got[i], got[j]
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Prunable != b.Prunable {
			return !a.Prunable
		}
		return !a.Expired && b.Expired
	})

	want := []PoolInfo{
		{Name: "Pool1", Prunable: false, Expired: false},
		{Name: "Pool1", Volumes: 2, Bytes: 100, Prunable: false, Expired: true},
		{Name: "Pool1", Prunable: true, Expired: false},
		{Name: "Pool1", Prunable: true, Expired: true},
		{Name: "Pool2", Volumes: 3, Bytes: 30, Prunable: false, Expired: false},
		{Name: "Pool2", Prunable: false, Expired: true},
		{Name: "Pool2", Volumes: 1, Bytes: 10, Prunable: true, Expired: false},
		{Name: "Pool2", Prunable: true, Expired: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("fillMissingPoolStates() =\n%v\nwant\n%v", got, want)
	}
}

func TestFillMissingPoolStatesEmpty(t *testing.T) {
	if got := fillMissingPoolStates(nil); len(got) != 0 {
		t.Errorf("fillMissingPoolStates(nil) = %v, want empty", got)
	}
}

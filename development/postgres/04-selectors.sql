-- Fixtures for the last_selector, consolidation and queue metrics.
-- All jobs belong to client c2-fd; times are relative to the init time.

-- c2-sel: every "last" selector picks a different job
--   last                 -> c2-sel.3 (E): the canceled (A, never started) and queued (C) jobs are skipped
--   last_successful      -> c2-sel.2 (I)
--   last_successful_full -> c2-sel.1 (F)
INSERT INTO public.job (job, name, type, level, jobstatus, schedtime, starttime, endtime, jobbytes, jobfiles, joberrors, filesetid)
    VALUES
        ('c2-sel.1', 'c2-sel', 'B', 'F', 'T', NOW() - interval '3 days', NOW() - interval '3 days', NOW() - interval '3 days' + interval '1h', 1000, 100, 0, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3')),
        ('c2-sel.2', 'c2-sel', 'B', 'I', 'T', NOW() - interval '2 days', NOW() - interval '2 days', NOW() - interval '2 days' + interval '1h', 200, 20, 0, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3')),
        ('c2-sel.3', 'c2-sel', 'B', 'I', 'E', NOW() - interval '1 day', NOW() - interval '1 day', NOW() - interval '1 day' + interval '1h', 50, 5, 3, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3')),
        ('c2-sel.4', 'c2-sel', 'B', 'I', 'A', NOW() - interval '12 hours', NULL, NOW() - interval '12 hours', 0, 0, 0, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3')),
        ('c2-sel.5', 'c2-sel', 'B', 'I', 'C', NOW() - interval '1 hour', NULL, NULL, 0, 0, 0, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3'));

-- c2-run: a running job (no EndTime yet)
INSERT INTO public.job (job, name, type, level, jobstatus, schedtime, starttime, jobbytes, jobfiles, filesetid)
    VALUES
        ('c2-run.1', 'c2-run', 'B', 'F', 'R', NOW() - interval '2 hours', NOW() - interval '2 hours', 10, 1, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3'));

-- c2-ai: always incremental job with consolidations (VirtualFull under the job's own name)
--   c2-ai.3: failed consolidation (level f)
--   c2-ai.4: successful consolidation, Start/EndTime backdated to c2-ai.2 (level F, StartTime < SchedTime)
--   c2-ai.5: running consolidation (level f)
INSERT INTO public.job (job, name, type, level, jobstatus, schedtime, starttime, endtime, realendtime, jobbytes, jobfiles, filesetid)
    VALUES
        ('c2-ai.1', 'c2-ai', 'B', 'I', 'T', NOW() - interval '5 days', NOW() - interval '5 days', NOW() - interval '5 days' + interval '1h', NOW() - interval '5 days' + interval '1h', 300, 30, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3')),
        ('c2-ai.2', 'c2-ai', 'B', 'I', 'T', NOW() - interval '4 days', NOW() - interval '4 days', NOW() - interval '4 days' + interval '1h', NOW() - interval '4 days' + interval '1h', 400, 40, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3')),
        ('c2-ai.3', 'c2-ai', 'B', 'f', 'f', NOW() - interval '3 days', NOW() - interval '3 days', NOW() - interval '3 days' + interval '10 minutes', NOW() - interval '3 days' + interval '10 minutes', 0, 0, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3')),
        ('c2-ai.4', 'c2-ai', 'B', 'F', 'T', NOW() - interval '2 days', NOW() - interval '4 days', NOW() - interval '4 days' + interval '1h', NOW() - interval '2 days' + interval '30 minutes', 5000, 500, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3'));
INSERT INTO public.job (job, name, type, level, jobstatus, schedtime, starttime, jobbytes, jobfiles, filesetid)
    VALUES
        ('c2-ai.5', 'c2-ai', 'B', 'f', 'R', NOW() - interval '1 hour', NOW() - interval '1 hour', 0, 0, (SELECT filesetid FROM public.fileset WHERE fileset = 'FileSet3'));

-- Consolidate job: no fileset
INSERT INTO public.job (job, name, type, level, jobstatus, schedtime, starttime, endtime, filesetid)
    VALUES
        ('Consolidate.1', 'Consolidate', 'O', 'F', 'T', NOW() - interval '2 days', NOW() - interval '2 days', NOW() - interval '2 days' + interval '1 minute', 0);

UPDATE public.job j SET
    clientid = (SELECT c.clientid FROM public.client c WHERE c.name = 'c2-fd'),
    poolid = (SELECT poolid FROM public.pool WHERE name = 'Pool2')
    WHERE j.name IN ('c2-sel', 'c2-run', 'c2-ai', 'Consolidate');

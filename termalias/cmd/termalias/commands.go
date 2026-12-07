package main

import (
	"errors"
	"flag"
	"fmt"
	"strings"
	"time"

	"termalias/checkpoint"
	"termalias/simulator"
)

func runMerge(args []string) error {
	fs := flag.NewFlagSet("merge", flag.ContinueOnError)
	groupID := fs.String("group", "", "conflict group ID")
	canonical := fs.String("canonical", "", "canonical surface to keep")
	surfaces := fs.String("surfaces", "", "comma-separated surfaces participating in the merge")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *groupID == "" || *canonical == "" || *surfaces == "" {
		return errors.New("merge requires -group, -canonical and -surfaces")
	}
	st, err := mustLoad()
	if err != nil {
		return err
	}
	svc, groups := serviceFromState(st)
	parts := splitCSV(*surfaces)
	if _, err := svc.Merge(*groupID, *canonical, parts); err != nil {
		return err
	}
	if err := writeBack(st, groups); err != nil {
		return err
	}
	g, _ := svc.Group(*groupID)
	fmt.Printf("merged group %s -> canonical %q\n", *groupID, g.Canonical)
	fmt.Printf("retained %d original alias mapping(s) and %d affected text ref(s)\n",
		len(g.Aliases), len(g.AffectedTexts()))
	return nil
}

func runUndo(args []string) error {
	fs := flag.NewFlagSet("undo", flag.ContinueOnError)
	groupID := fs.String("group", "", "conflict group ID")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *groupID == "" {
		return errors.New("undo requires -group")
	}
	st, err := mustLoad()
	if err != nil {
		return err
	}
	svc, groups := serviceFromState(st)
	if _, err := svc.Undo(*groupID); err != nil {
		return err
	}
	if err := writeBack(st, groups); err != nil {
		return err
	}
	g, _ := svc.Group(*groupID)
	fmt.Printf("undid merge on group %s; status=%s; %d original alias mapping(s) still present\n",
		*groupID, g.Status, len(g.Aliases))
	return nil
}

func runSync(args []string) error {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	mode := fs.String("mode", "empty", "empty|transient|sample")
	failures := fs.Int("failures", 2, "transient failures before success (mode=transient)")
	attempts := fs.Int("attempts", 4, "max local retry attempts")
	authoritative := fs.Bool("require-authoritative", false, "reject placeholder payloads")
	if err := fs.Parse(args); err != nil {
		return err
	}

	var m simulator.Mode
	switch *mode {
	case "empty":
		m = simulator.ModeEmpty
	case "transient":
		m = simulator.ModeTransient
	case "sample":
		m = simulator.ModeSample
	default:
		return fmt.Errorf("unknown mode %q", *mode)
	}
	sim := simulator.New(m, *failures, sampleAliases(), sampleConcepts())
	res, err := simulator.RetryFetch(sim, *attempts, 0)
	if err != nil {
		return err
	}
	fmt.Printf("sync attempts=%d retried=%t empty=%t source=%s\n",
		res.Attempts, res.Retried, res.Empty, res.Response.Source)
	for _, w := range res.Warnings {
		fmt.Printf("warning: %s\n", w)
	}
	if *authoritative {
		if _, err := simulator.RequireAuthoritative(res); err != nil {
			fmt.Printf("refused: %v\n", err)
			return err
		}
	}
	if res.Empty {
		fmt.Println("upstream returned the empty-result sample; local state left unchanged")
	}
	return nil
}

func runCheckpoint(args []string) error {
	fs := flag.NewFlagSet("checkpoint", flag.ContinueOnError)
	label := fs.String("label", "", "checkpoint label")
	if err := fs.Parse(args); err != nil {
		return err
	}
	s, err := openStore()
	if err != nil {
		return err
	}
	if *label == "" {
		history, err := s.History()
		if err != nil {
			return err
		}
		for _, cp := range history {
			fmt.Printf("seq=%d label=%s at=%s stateVersion=%d groups=%d\n",
				cp.Seq, cp.Label, cp.CreatedAt, cp.State.Version, len(cp.State.Groups))
		}
		return nil
	}
	cp, err := s.Checkpoint(*label, nowRFC3339())
	if err != nil {
		return err
	}
	fmt.Printf("checkpoint seq=%d label=%s saved (%d groups)\n", cp.Seq, cp.Label, len(cp.State.Groups))
	return nil
}

func runRollback(args []string) error {
	fs := flag.NewFlagSet("rollback", flag.ContinueOnError)
	ref := fs.String("to", "", "checkpoint label or seq")
	force := fs.Bool("force", false, "proceed after reviewing divergent later commits")
	conflictGroup := fs.String("concurrent-group", "", "group ID with a pending change from another side")
	side := fs.String("side", "worker-2", "name of the other side making the concurrent change")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *ref == "" {
		return errors.New("rollback requires -to")
	}
	s, err := openStore()
	if err != nil {
		return err
	}
	rb := checkpoint.New(s)
	report, err := rb.Compare(*ref)
	if err != nil {
		return err
	}
	printReport(report)

	var pending []checkpoint.PendingChange
	if *conflictGroup != "" {
		pending = append(pending, checkpoint.PendingChange{
			GroupID: *conflictGroup,
			Side:    *side,
			Summary: "concurrent edit in progress",
		})
	}
	restored, report, err := rb.Rollback(*ref, pending, *force)
	if err != nil {
		return err
	}
	if _, err := s.Save(restored, nowRFC3339()); err != nil {
		return err
	}
	fmt.Printf("rollback complete; new state version=%d\n", restored.Version)
	return nil
}

func runHistory(args []string) error {
	st, err := mustLoad()
	if err != nil {
		return err
	}
	svc, _ := serviceFromState(st)
	for _, ev := range svc.Events() {
		fmt.Printf("seq=%d kind=%s group=%s %s->%s\n", ev.Seq, ev.Kind, ev.GroupID, ev.Before, ev.After)
	}
	return nil
}

func printReport(r checkpoint.Report) {
	fmt.Printf("rollback report: targetSeq=%d currentVersion=%d laterCommits=%d changedGroups=%d\n",
		r.TargetSeq, r.CurrentVersion, r.SubsequentCommit, len(r.Diffs))
	for _, d := range r.Diffs {
		fmt.Printf("  diff group=%s %s->%s newGroup=%t removedGroup=%t surfacesAdded=%v surfacesRemoved=%v\n",
			d.GroupID, d.FromStatus, d.ToStatus, d.Added, d.Removed, d.SurfaceAdded, d.SurfaceRemoved)
	}
}

func splitCSV(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func nowRFC3339() string { return time.Now().UTC().Format(time.RFC3339) }

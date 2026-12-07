package main

import (
	"errors"
	"fmt"

	"termalias/checkpoint"
	"termalias/simulator"
	"termalias/term"
)

func runDemo() error {
	fmt.Println("== 1. detect conflicts grouped by concept/module/language ==")
	st, err := detectState()
	if err != nil {
		return err
	}
	st, err = persist(st)
	if err != nil {
		return err
	}
	printGroups(st)

	var target string
	var homonymGroup string
	for _, g := range st.Groups {
		if g.ConceptID == "c_account" && g.Module == "billing" && g.Language == "en" {
			target = g.ID
		}
		if g.ConceptID == "c_ledger" && g.Language == "zh" {
			homonymGroup = g.ID
		}
	}

	fmt.Println("\n== 2. homonyms are surfaced and refuse to merge ==")
	for _, h := range st.Homonyms {
		fmt.Printf("homonym: surface=%q module=%s lang=%s concepts=%v\n",
			h.Surface, h.Module, h.Language, h.Concepts)
	}
	svc, groups := serviceFromState(st)
	_, err = svc.Merge(homonymGroup, "账号", []string{"账号", "账目"})
	fmt.Printf("attempt to merge homonym group -> %v\n", err)

	fmt.Println("\n== 3. merge a real conflict; original mappings and texts survive ==")
	ev, err := svc.Merge(target, "Account", []string{"Account", "acct", "ACCT"})
	if err != nil {
		return err
	}
	fmt.Printf("event: %+v\n", ev)
	if err := writeBack(st, groups); err != nil {
		return err
	}
	st, _ = mustLoad()

	fmt.Println("\n== 4. undo the merge without losing alias provenance ==")
	svc, groups = serviceFromState(st)
	if _, err := svc.Undo(target); err != nil {
		return err
	}
	if err := writeBack(st, groups); err != nil {
		return err
	}
	st, _ = mustLoad()
	for _, g := range st.Groups {
		if g.ID == target {
			fmt.Printf("after undo: status=%s surfaces=%v aliasesKept=%d textsKept=%d\n",
				g.Status, g.Surfaces(), len(g.Aliases), len(g.AffectedTexts()))
		}
	}

	fmt.Println("\n== 5. incoming aliases force merged groups back to pending ==")
	svc, groups = serviceFromState(st)
	if _, err := svc.Merge(target, "Account", []string{"Account", "acct", "ACCT"}); err != nil {
		return err
	}
	if err := writeBack(st, groups); err != nil {
		return err
	}
	st, _ = mustLoad()
	updated := term.Ingest(append([]term.ConflictGroup(nil), st.Groups...), newAliasBatch())
	st.Groups = updated
	st, err = persist(st)
	if err != nil {
		return err
	}
	for _, g := range st.Groups {
		if g.ConceptID == "c_service" {
			fmt.Printf("group %s status=%s surfaces=%v (new conflict auto-pending)\n",
				g.ID, g.Status, g.Surfaces())
		}
	}

	fmt.Println("\n== 6. Go interface simulator: empty sample + local retry ==")
	sim := simulator.New(simulator.ModeTransient, 2, sampleAliases(), sampleConcepts())
	res, err := simulator.RetryFetch(sim, 4, 0)
	if err != nil {
		return err
	}
	fmt.Printf("retry result: attempts=%d empty=%t placeholder=%t\n",
		res.Attempts, res.Empty, simulator.IsPlaceholder(res.Response))
	if _, err := simulator.RequireAuthoritative(res); err != nil {
		fmt.Printf("placeholder guard: %v\n", err)
	}

	fmt.Println("\n== 7. checkpoints and guarded rollback ==")
	s, err := openStore()
	if err != nil {
		return err
	}
	st, err = mustLoad()
	if err != nil {
		return err
	}

	// Start step 7 from a clean pending state so the baseline checkpoint
	// captures the pre-merge content we later roll back to.
	svc, groups = serviceFromState(st)
	if st.Group(target).Status == term.StatusMerged {
		if _, err := svc.Undo(target); err != nil {
			return err
		}
	}
	if err := writeBack(st, groups); err != nil {
		return err
	}
	st, err = mustLoad()
	if err != nil {
		return err
	}

	// Checkpoint BEFORE the later edit so there is a real subsequent commit.
	cp, err := s.Checkpoint("baseline", nowRFC3339())
	if err != nil {
		return err
	}
	fmt.Printf("checkpoint %q seq=%d saved while target is %s (state version %d)\n",
		cp.Label, cp.Seq, cp.State.Group(target).Status, cp.State.Version)

	st, err = mustLoad()
	if err != nil {
		return err
	}
	svc, groups = serviceFromState(st)
	if _, err := svc.Merge(target, "Account", []string{"Account", "acct", "ACCT"}); err != nil {
		return err
	}
	if err := writeBack(st, groups); err != nil {
		return err
	}
	st, _ = mustLoad()
	fmt.Printf("later commit saved: state version %d, target group now merged\n", st.Version)

	rb := checkpoint.New(s)
	report, err := rb.Compare("baseline")
	if err != nil {
		return err
	}
	printReport(report)
	if report.SubsequentCommit == 0 || len(report.Diffs) == 0 {
		return fmt.Errorf("expected later commits and diffs before rollback")
	}

	_, _, err = rb.Rollback("baseline", nil, false)
	var suspended *checkpoint.SuspendedError
	if errors.As(err, &suspended) {
		fmt.Printf("rollback paused without force: %v\n", suspended)
	}

	pending := []checkpoint.PendingChange{{
		GroupID: target,
		Side:    "worker-2",
		Summary: "editing the same group concurrently",
	}}
	_, _, err = rb.Rollback("baseline", pending, true)
	if errors.As(err, &suspended) {
		fmt.Printf("rollback paused on concurrent change: %v\n", suspended)
	}

	restored, _, err := rb.Rollback("baseline", nil, true)
	if err != nil {
		return err
	}
	if _, err := s.Save(restored, nowRFC3339()); err != nil {
		return err
	}
	fmt.Printf("rollback applied after review; restored version=%d groups=%d\n",
		restored.Version, len(restored.Groups))

	fmt.Println("\ndemo complete: all invariants exercised")
	return nil
}

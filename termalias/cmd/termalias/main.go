// Command termalias is the local terminology alias-conflict tool.
//
// Run `termalias demo` for an end-to-end scripted walkthrough, or
// `termalias -h` for the individual subcommands.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"termalias/merge"
	"termalias/store"
	"termalias/term"
)

var dataDir = envOr("TERMALIAS_DATA_DIR", ".termalias-data")

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cmd := os.Args[1]
	args := os.Args[2:]
	var err error
	switch cmd {
	case "detect":
		err = runDetect(args)
	case "groups":
		err = runGroups(args)
	case "merge":
		err = runMerge(args)
	case "undo":
		err = runUndo(args)
	case "sync":
		err = runSync(args)
	case "checkpoint":
		err = runCheckpoint(args)
	case "rollback":
		err = runRollback(args)
	case "history":
		err = runHistory(args)
	case "demo":
		err = runDemo()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprint(os.Stderr, `termalias - local terminology alias-conflict tool

usage: termalias <command> [flags]

commands:
  detect       detect conflicts from sample aliases and persist state
  groups       list conflict groups (concept/module/language)
  merge        merge a group under a canonical surface
  undo         undo a merge without losing original mappings
  sync         call the Go interface simulator (empty sample + local retry)
  checkpoint   create / list checkpoints
  rollback     guarded rollback to a checkpoint (compares later commits)
  history      print merge/undo event history
  demo         end-to-end scripted walkthrough
`)
}

func openStore() (*store.Store, error) {
	return store.Open(dataDir)
}

func runDetect(args []string) error {
	fs := flag.NewFlagSet("detect", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := detectState()
	if err != nil {
		return err
	}
	st, err = persist(st)
	if err != nil {
		return err
	}
	printGroups(st)
	fmt.Printf("\ndetected %d conflict group(s), %d homonym pair(s)\n", len(st.Groups), len(st.Homonyms))
	return nil
}

func detectState() (store.State, error) {
	detector := term.NewDetector(sampleConcepts())
	groups, homonyms := detector.Detect(sampleAliases())
	return store.State{
		Concepts: sampleConcepts(),
		Groups:   groups,
		Homonyms: homonyms,
	}, nil
}

func persist(st store.State) (store.State, error) {
	s, err := openStore()
	if err != nil {
		return store.State{}, err
	}
	return s.Save(st, time.Now().UTC().Format(time.RFC3339))
}

func runGroups(args []string) error {
	fs := flag.NewFlagSet("groups", flag.ContinueOnError)
	if err := fs.Parse(args); err != nil {
		return err
	}
	st, err := mustLoad()
	if err != nil {
		return err
	}
	printGroups(st)
	return nil
}

func mustLoad() (store.State, error) {
	st, err := openStore()
	if err != nil {
		return store.State{}, err
	}
	loaded, err := st.Load()
	if err != nil {
		return store.State{}, err
	}
	if loaded.Version == 0 {
		return store.State{}, fmt.Errorf("no state yet; run `termalias detect` first")
	}
	return loaded, nil
}

func printGroups(st store.State) {
	for _, g := range st.Groups {
		fmt.Printf("[%s] %s concept=%s module=%s lang=%s surfaces=%v\n",
			g.Status, g.ID, g.ConceptID, g.Module, g.Language, g.Surfaces())
		if g.Canonical != "" {
			fmt.Printf("    canonical=%s\n", g.Canonical)
		}
		for _, ref := range g.AffectedTexts() {
			fmt.Printf("    text: %s -> %s\n", ref.Location, ref.Excerpt)
		}
	}
}

func serviceFromState(st store.State) (*merge.Service, []term.ConflictGroup) {
	groups := append([]term.ConflictGroup(nil), st.Groups...)
	return merge.NewService(groups, st.Homonyms), groups
}

func writeBack(st store.State, groups []term.ConflictGroup) error {
	s, err := openStore()
	if err != nil {
		return err
	}
	current, err := s.Load()
	if err != nil {
		return err
	}
	current.Groups = groups
	_, err = s.Save(current, time.Now().UTC().Format(time.RFC3339))
	return err
}

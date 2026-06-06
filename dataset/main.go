// Commande dataset : pipeline du dataset compagnon (récupération des sources →
// format canonique floc.dataset.v1). Registre de sous-commandes (défaut : build).
//
//	go run .            # build (défaut)
//	go run . build [-lwin f.xlsx] [-cache dir] [-refresh] [-out dir]
//	go run . verify [-dir dataset/out]
package main

import (
	"fmt"
	"os"

	"github.com/floc/floc-dataset/cmd"
)

func main() {
	commands := map[string]func(args []string){
		"build":      cmd.Build,
		"verify":     cmd.Verify,
		"coverage":   cmd.Coverage,
		"matchprobe": cmd.MatchProbe,
	}
	cmdName := "build"
	if len(os.Args) >= 2 {
		cmdName = os.Args[1]
	}
	fn, ok := commands[cmdName]
	if !ok {
		panic(fmt.Errorf("commande inconnue %q", cmdName))
	}
	var args []string
	if len(os.Args) > 2 {
		args = os.Args[2:]
	}
	fn(args)
}

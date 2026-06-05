// Commande floc : backend monolithe modulaire (binaire unique). Sert les services
// applicatifs (cave, bottle, sync) sur un endpoint Connect. Registre de
// sous-commandes (défaut : api), chacune câblée par cmd.Bootstrap.
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/floc/floc/cmd"
)

func main() {
	commands := map[string]func(ctx context.Context, env cmd.Env, services cmd.Services){
		"api": cmd.ApiCmd,
	}
	cmdName := "api"
	if len(os.Args) >= 2 {
		cmdName = os.Args[1]
	}
	fn, ok := commands[cmdName]
	if !ok {
		panic(fmt.Errorf("commande inconnue %q", cmdName))
	}
	cmd.Bootstrap(cmdName, fn)
}

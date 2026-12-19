package main

import (
	"fmt"
	"os"

	"agentfactory/internal/runner"
	"agentfactory/internal/spec"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Uso: agentfactory <comando> [argumentos]")
		fmt.Println("")
		fmt.Println("Comandos disponíveis:")
		fmt.Println("  run <spec-file>")
		os.Exit(1)
	}

	comando := os.Args[1]

	switch comando {
	case "run":
		if len(os.Args) < 3 {
			fmt.Println("Uso: agentfactory run <spec-file>")
			os.Exit(1)
		}
		specFile := os.Args[2]
		s, err := spec.Parse(specFile)
		if err != nil {
			fmt.Printf("Erro ao parsear spec: %v\n", err)
			os.Exit(1)
		}
		r := runner.New(".", "", s)
		if err := r.Run(); err != nil {
			fmt.Printf("Erro ao executar pipeline: %v\n", err)
			os.Exit(1)
		}
		fmt.Println("Pipeline concluído com sucesso!")
	default:
		fmt.Printf("Comando desconhecido: %s\n", comando)
		os.Exit(1)
	}
}
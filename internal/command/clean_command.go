package command

import (
	"fmt"

	"github.com/ast-metrics/ast-metrics/internal/architecture/repo"
	"github.com/ast-metrics/ast-metrics/internal/cli"
	"github.com/ast-metrics/ast-metrics/internal/storage"
)

type CleanCommand struct {
	Storage *storage.Workdir
}

func NewCleanCommand(storage *storage.Workdir) *CleanCommand {
	return &CleanCommand{
		Storage: storage,
	}
}

func (v *CleanCommand) Execute() error {
	fmt.Print(cli.ScreenHeader("Clean"))
	fmt.Println()
	v.Storage.Purge()
	if r, err := repo.Open("."); err == nil {
		if err := r.Purge(); err != nil {
			return err
		}
	}
	cli.PrintSuccess("Workdir cleaned")
	return nil
}

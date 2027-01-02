package main

import (
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/internal/cli"
	"github.com/luannt2002/eais/modules/chatbot"
	"github.com/luannt2002/eais/modules/nl2sql"
	"github.com/luannt2002/eais/modules/reconcile"
	"github.com/luannt2002/eais/modules/sheetops"
)

func init() {
	cli.SetModules([]module.Module{
		chatbot.New(),
		sheetops.New(),
		reconcile.New(),
		nl2sql.New(),
	})
}

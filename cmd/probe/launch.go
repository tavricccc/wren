package main

import (
	"fmt"
	"os"
	"time"

	"github.com/egoist/mygo"
	"wingo/internal/launcher"
)

func init() {
	if len(os.Args) < 2 || os.Args[1] != "find" {
		return
	}
	mygo.App.WhenReady(func() {
		go func() {
			x := launcher.NewIndex(launcher.LoadUsage())
			t := time.Now()
			err := x.Build()
			fmt.Println("index", x.Len(), time.Since(t), err)
			for _, q := range os.Args[2:] {
				fmt.Println("==", q)
				for _, r := range x.Search(q, 5) {
					fmt.Printf("  %3d %s  (%s)\n", r.Score, r.Title, r.Sub)
				}
			}
			mygo.App.Quit()
		}()
	})
	mygo.App.Run()
	os.Exit(0)
}

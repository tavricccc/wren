package main

import (
	"fmt"
	"os"
	"time"

	"wingo/internal/everything"
)

func init() {
	if len(os.Args) < 3 || os.Args[1] != "ev" {
		return
	}
	t := time.Now()
	hits, err := everything.Search(os.Args[2], 8)
	fmt.Println(time.Since(t), err)
	for _, h := range hits {
		fmt.Println(h.Folder, h.Path)
	}
	os.Exit(0)
}

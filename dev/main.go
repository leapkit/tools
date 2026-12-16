package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"go.leapkit.dev/tools/dev/internal/rebuilder"
	"go.leapkit.dev/tools/internal/flagutil"
)

func main() {
	if _, err := flagutil.Parse(flag.CommandLine, os.Args[1:]); err != nil {
		fmt.Println("[error] parsing flags:", err)
		return
	}

	err := rebuilder.Serve(context.Background())
	if err != nil {
		fmt.Println("[error] starting the server:", err)
	}
}

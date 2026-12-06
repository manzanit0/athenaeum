// Command kfxdump prints the structure of a KFX container: its info and
// every fragment, for working out how a book is laid out.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/manzanit0/athenaeum/pkg/kfx"
)

func main() {
	symbols := flag.String("symbols", "", "file listing the YJ_symbols names, one per line, in order, instead of the built in table")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: kfxdump [-symbols yj_symbols.txt] book.kfx")
		flag.PrintDefaults()
	}
	flag.Parse()
	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*symbols, flag.Arg(0)); err != nil {
		fmt.Fprintln(os.Stderr, "kfxdump:", err)
		os.Exit(1)
	}
}

func run(symbolsFile, bookFile string) error {
	var names []string
	if symbolsFile != "" {
		var err error
		if names, err = readNames(symbolsFile); err != nil {
			return err
		}
	}
	data, err := os.ReadFile(bookFile)
	if err != nil {
		return err
	}
	c, err := kfx.Open(data, kfx.Options{YJSymbols: names})
	if err != nil {
		return err
	}
	fmt.Printf("container version %d, %d entities\n", c.Version, len(c.Entities))
	fmt.Printf("info: %s\n\n", c.Info.Format(c.Symbols))
	for _, e := range c.Entities {
		fmt.Printf("%s %s (%d bytes)", c.Name(uint64(e.Type)), c.Name(uint64(e.ID)), len(e.Data))
		if !e.IsIon() {
			fmt.Println(" raw")
			continue
		}
		v, err := e.Value()
		if err != nil {
			fmt.Printf(" invalid Ion: %v\n", err)
			continue
		}
		fmt.Printf("\n  %s\n", v.Format(c.Symbols))
	}
	return nil
}

// readNames reads the non-empty lines of file.
func readNames(file string) ([]string, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var names []string
	s := bufio.NewScanner(f)
	for s.Scan() {
		if name := strings.TrimSpace(s.Text()); name != "" {
			names = append(names, name)
		}
	}
	return names, s.Err()
}

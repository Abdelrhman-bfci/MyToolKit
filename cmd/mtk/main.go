// Command mtk imports SoapUI projects and runs mocks without the window.
package main

import (
	"fmt"
	"os"
	"os/signal"
	"strconv"

	"mytoolkit/internal/mock"
	"mytoolkit/internal/project"
	"mytoolkit/internal/soapui"
)

const usage = `Usage:
  mtk import <soapui-project.xml> <new-folder>   copy a SoapUI project
  mtk info <project-folder>                      count what a project contains
  mtk mock <project-folder> [name[:port]] ...    run mocks (all when no name is given)`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
}

func info(p *project.Project) {
	reqs, ops, res := 0, 0, 0
	for _, i := range p.Interfaces {
		reqs += len(i.Requests)
	}
	for _, m := range p.Mocks {
		ops += len(m.Operations)
		for _, o := range m.Operations {
			res += len(o.Responses)
		}
	}
	fmt.Printf("%s: interfaces=%d requests=%d mocks=%d operations=%d responses=%d\n", p.Name, len(p.Interfaces), reqs, len(p.Mocks), ops, res)
	for _, n := range p.ImportNotes {
		fmt.Println("  note:", n)
	}
}

func run(a []string) error {
	switch {
	case len(a) == 3 && a[0] == "import":
		p, err := soapui.Import(a[1], a[2])
		if err != nil {
			return err
		}
		info(p)
		return nil
	case len(a) == 2 && a[0] == "info":
		p, err := project.Load(a[1])
		if err != nil {
			return err
		}
		info(p)
		return nil
	case len(a) >= 2 && a[0] == "mock":
		p, err := project.Load(a[1])
		if err != nil {
			return err
		}
		ports := map[string]int{}
		for _, n := range a[2:] {
			port := 0
			for i := len(n) - 1; i > 0; i-- {
				if n[i] == ':' {
					if v, err := strconv.Atoi(n[i+1:]); err == nil {
						port, n = v, n[:i]
					}
					break
				}
			}
			ports[n] = port
		}
		g := mock.NewManager()
		g.OnEntry = func(e mock.Entry) {
			fmt.Printf("%s %s %s -> %s [%d] %dms %s\n", e.Time.Format("15:04:05"), e.Method, e.URL, e.Response, e.Status, e.Ms, e.Error)
			for _, n := range e.Notes {
				fmt.Println("   ", n)
			}
		}
		started := 0
		for _, m := range p.Mocks {
			port, ok := ports[m.Name]
			if len(ports) > 0 && !ok {
				continue
			}
			if port > 0 {
				m.Port = port
			}
			if err := g.Start(p, m.ID); err != nil {
				return err
			}
			started++
			fmt.Printf("%s is running on port %d, path %s\n", m.Name, m.Port, m.Path)
		}
		if started == 0 {
			return fmt.Errorf("no mock to run")
		}
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt)
		<-c
		g.StopAll()
		return nil
	}
	fmt.Println(usage)
	return nil
}

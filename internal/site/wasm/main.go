//go:build js && wasm

// The program that makes the pages in the reader's browser. The service worker
// (web/worker.js) starts it and passes requests on.
package main

import (
	"syscall/js"

	"overgeared-codex/internal/site"
)

func main() {
	var pages *site.Pages
	functions := map[string]func(args []js.Value) (any, error){
		// open takes the index file and the base of the site.
		"open": func(args []js.Value) (any, error) {
			l, err := site.Open(content(args[0]))
			if err != nil {
				return nil, err
			}
			pages = site.NewPages(l, args[1].String())
			return nil, nil
		},
		// missing takes the bookmark and returns the files to load for it.
		"missing": func(args []js.Value) (any, error) {
			var files []any
			for _, f := range pages.Missing(args[0].Int()) {
				files = append(files, f)
			}
			return files, nil
		},
		"load": func(args []js.Value) (any, error) { return nil, pages.Load(args[0].String(), content(args[1])) },
		// get takes the address, whether a form is sent, the form, the bookmark
		// and whom the timeline follows.
		"get": func(args []js.Value) (any, error) {
			a, err := pages.Get(args[0].String(), args[1].Bool(), args[2].String(), site.Reader{Bookmark: args[3].Int(), Follow: args[4].String()})
			if err != nil {
				return nil, err
			}
			header := map[string]any{}
			for name := range a.Header {
				header[name] = a.Header.Get(name)
			}
			body := js.Global().Get("Uint8Array").New(len(a.Body))
			js.CopyBytesToJS(body, a.Body)
			return map[string]any{"status": a.Status, "header": header, "body": body, "bookmark": a.Reader.Bookmark, "follow": a.Reader.Follow}, nil
		},
	}
	codex := map[string]any{}
	for name, f := range functions {
		codex[name] = js.FuncOf(func(_ js.Value, args []js.Value) any {
			value, err := f(args)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			return map[string]any{"value": value}
		})
	}
	js.Global().Set("codex", codex)
	select {}
}

func content(array js.Value) []byte {
	b := make([]byte, array.Get("length").Int())
	js.CopyBytesToGo(b, array)
	return b
}

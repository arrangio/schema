//go:build js && wasm

package main

import (
	"encoding/json"
	"syscall/js"

	"github.com/arrangio/schema"
	"github.com/arrangio/schema/runner"
)

type wasmResponse struct {
	OK       bool             `json:"ok"`
	Error    string           `json:"error,omitempty"`
	Doc      *schema.Document `json:"doc,omitempty"`
	Solution *schema.Solution `json:"solution,omitempty"`
}

func encodeResponse(resp wasmResponse) string {
	data, err := json.Marshal(resp)
	if err != nil {
		return `{"ok":false,"error":"failed to marshal response"}`
	}
	return string(data)
}

func solveYAML(_ js.Value, args []js.Value) any {
	if len(args) < 1 {
		return encodeResponse(wasmResponse{OK: false, Error: "missing yaml argument"})
	}
	doc, err := schema.ParseYAML([]byte(args[0].String()))
	if err != nil {
		return encodeResponse(wasmResponse{OK: false, Error: err.Error()})
	}
	sol, err := runner.SolveWithLimits(doc, schema.DefaultWebLimits())
	if err != nil {
		return encodeResponse(wasmResponse{OK: false, Error: err.Error()})
	}
	return encodeResponse(wasmResponse{
		OK:       true,
		Doc:      doc,
		Solution: sol,
	})
}

func main() {
	js.Global().Set("arrangioSolveYAML", js.FuncOf(solveYAML))
	js.Global().Set("arrangioReady", true)
	select {}
}

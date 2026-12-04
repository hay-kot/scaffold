package sdk_test

import (
	"context"
	"fmt"
	"testing/fstest"

	"github.com/hay-kot/scaffold/sdk"
)

func Example() {
	fsys := fstest.MapFS{
		"scaffold.yaml": {Data: []byte(`
questions:
  - name: name
    prompt: {message: "Your name"}
    validate: {required: true}
  - name: shout
    prompt: {confirm: "Shout?"}
`)},
		"templates/hello.txt": {Data: []byte(`{{ if .Scaffold.shout }}HELLO{{ else }}hello{{ end }}, {{ .Scaffold.name }}`)},
	}

	tmpl, err := sdk.Load(fsys)
	if err != nil {
		panic(err)
	}

	res, _ := tmpl.Resolve(map[string]any{})
	fmt.Println("errors:", res.Errors.Fields)

	result, err := tmpl.Render(context.Background(), map[string]any{"name": "Ada", "shout": "true"})
	if err != nil {
		panic(err)
	}
	for _, f := range result.Files {
		fmt.Printf("%s: %s\n", f.Path, f.Data)
	}

	// Output:
	// errors: map[name:input cannot be empty]
	// hello.txt: HELLO, Ada
}

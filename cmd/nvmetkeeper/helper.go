package main

import (
	"fmt"
	"reflect"

	"github.com/spf13/cobra"
)

func registerStringFlag(cmd *cobra.Command, val *string, name string, usage string, completion cobra.CompletionFunc) {
	cmd.PersistentFlags().StringVar(val, name, "", usage)
	Check(cmd.RegisterFlagCompletionFunc(name, completion))
	Check(cmd.MarkPersistentFlagRequired(name))
}

func BindFlags(cmd *cobra.Command, opts any) {
	v := reflect.ValueOf(opts).Elem()
	t := v.Type()

	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		name := field.Tag.Get("flag")
		if name == "" {
			continue
		}
		usage := field.Tag.Get("usage")

		switch ptr := v.Field(i).Addr().Interface().(type) {
		case *string:
			cmd.PersistentFlags().StringVar(ptr, name, *ptr, usage)
		case *bool:
			cmd.PersistentFlags().BoolVar(ptr, name, *ptr, usage)
		case *int:
			cmd.PersistentFlags().IntVar(ptr, name, *ptr, usage)
		default:
			panic(fmt.Sprintf("unsupported var type: %T", ptr))
		}

		required := field.Tag.Get("required")
		if required == "true" {
			Check(cmd.MarkPersistentFlagRequired(name))
		}

		switch field.Tag.Get("complete") {
		case "":
			Check(cmd.RegisterFlagCompletionFunc(name, cobra.NoFileCompletions))
		case "-", "file":
			// do nothing
		}
	}
}

func Check(err error) {
	if err != nil {
		panic(err)
	}
}

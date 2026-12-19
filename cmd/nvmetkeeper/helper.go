package main

import (
	"reflect"

	"github.com/spf13/cobra"
)

func registerStringFlag(cmd *cobra.Command, val *string, name string, usage string, completion cobra.CompletionFunc) {
	cmd.PersistentFlags().StringVar(val, name, "", usage)
	cmd.RegisterFlagCompletionFunc(name, completion)
	cmd.MarkPersistentFlagRequired(name)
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
		}

		required := field.Tag.Get("required")
		if required == "true" {
			_ = cmd.MarkPersistentFlagRequired(name)
		}

		switch field.Tag.Get("complete") {
		case "":
			cmd.RegisterFlagCompletionFunc(name, cobra.NoFileCompletions)
		case "-", "file":
			// do nothing
		}
	}
}

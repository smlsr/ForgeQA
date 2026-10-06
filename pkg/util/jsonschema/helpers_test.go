package jsonschema

import (
	"reflect"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

func newOf(s common.SchemaSpec) any { return reflect.New(s.Type).Interface() }

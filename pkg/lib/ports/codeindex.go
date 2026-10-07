package ports

import (
	"context"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/common"
)

// CodeIndex answers symbol and impact questions about the repository under test.
type CodeIndex interface {
	// Symbols lists the symbols defined at ref.
	Symbols(ctx context.Context, ref string) ([]common.CodeSymbol, error)
	// References lists the symbols that refer to the named symbol.
	References(ctx context.Context, symbol string) ([]common.CodeSymbol, error)
	// Impact walks references from seeds (file paths or symbol names) up to depth
	// hops and returns what it reaches. A negative depth returns ErrInvalid.
	Impact(ctx context.Context, seeds []string, depth int) (common.ImpactSet, error)
}

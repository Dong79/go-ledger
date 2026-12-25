package server

import (
	"github.com/jackc/pgx/v5/pgxpool"

	ledgerv1 "github.com/Dong79/go-ledger/gen/ledger/v1"
)

// LedgerServer implements the ledgerv1.LedgerServiceServer gRPC interface.
type LedgerServer struct {
	ledgerv1.UnimplementedLedgerServiceServer
	pool *pgxpool.Pool
}

// Compile-time check that LedgerServer satisfies the generated interface.
var _ ledgerv1.LedgerServiceServer = (*LedgerServer)(nil)

func New(pool *pgxpool.Pool) *LedgerServer {
	return &LedgerServer{pool: pool}
}

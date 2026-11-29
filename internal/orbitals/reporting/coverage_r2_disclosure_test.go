package reporting

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	financialtypes "github.com/osmai4603-collab/accounting_engine/internal/kernel/types"
	publicreporting "github.com/osmai4603-collab/accounting_engine/pkg/api/v1/reporting"
	"github.com/osmai4603-collab/accounting_engine/pkg/spi/standards"
)

type covR2ProviderFunc func(context.Context, publicreporting.DisclosureQuery) ([]publicreporting.StructuredDisclosure, error)

func (f covR2ProviderFunc) Name() string { return "r2-provider" }

func (f covR2ProviderFunc) GetDisclosures(
	ctx context.Context, query publicreporting.DisclosureQuery,
) ([]publicreporting.StructuredDisclosure, error) {
	return f(ctx, query)
}

func covR2DisclosureQuery() (financialtypes.CompanyID, publicreporting.DisclosureQuery) {
	companyID := financialtypes.CompanyID(uuid.New())
	period := publicreporting.DisclosurePeriod{
		StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		EndDate:   time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC),
	}
	return companyID, publicreporting.DisclosureQuery{CompanyID: companyID, Period: period}
}

func covR2ValidDisclosure(
	companyID financialtypes.CompanyID,
	query publicreporting.DisclosureQuery,
	code, standard, version, currency string,
) publicreporting.StructuredDisclosure {
	return publicreporting.StructuredDisclosure{
		CompanyID:         companyID,
		Code:              code,
		Title:             "R2 note",
		StandardReference: standard,
		Period:            query.Period,
		Currency:          currency,
		Version:           version,
		Source:            []publicreporting.DisclosureSource{{Kind: "contract", Reference: "ref"}},
		Data:              map[string]any{"amount": json.Number("1")},
	}
}

func TestCoverageR2DisclosureRegistryGetDisclosuresBranches(t *testing.T) {
	companyID, query := covR2DisclosureQuery()
	registry, err := NewDisclosureRegistry([]standards.DisclosureProvider{
		covR2ProviderFunc(func(context.Context, publicreporting.DisclosureQuery) ([]publicreporting.StructuredDisclosure, error) {
			return nil, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}

	if _, err := registry.GetDisclosures(context.Background(), publicreporting.DisclosureQuery{}); !errors.Is(err, ErrInvalidDisclosureQuery) {
		t.Fatalf("invalid query error = %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancelRegistry, err := NewDisclosureRegistry([]standards.DisclosureProvider{
		covR2ProviderFunc(func(context.Context, publicreporting.DisclosureQuery) ([]publicreporting.StructuredDisclosure, error) {
			cancel()
			return []publicreporting.StructuredDisclosure{
				covR2ValidDisclosure(companyID, query, "N1", "IFRS 7", "v1", "USD"),
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cancelRegistry.GetDisclosures(ctx, query); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancel-after-provider error = %v", err)
	}

	invalidRegistry, err := NewDisclosureRegistry([]standards.DisclosureProvider{
		covR2ProviderFunc(func(context.Context, publicreporting.DisclosureQuery) ([]publicreporting.StructuredDisclosure, error) {
			return []publicreporting.StructuredDisclosure{
				covR2ValidDisclosure(financialtypes.CompanyID(uuid.New()), query, "N1", "IFRS 7", "v1", "USD"),
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := invalidRegistry.GetDisclosures(context.Background(), query); !errors.Is(err, ErrInvalidDisclosure) {
		t.Fatalf("invalid provider disclosure error = %v", err)
	}

	sortRegistry, err := NewDisclosureRegistry([]standards.DisclosureProvider{
		covR2ProviderFunc(func(context.Context, publicreporting.DisclosureQuery) ([]publicreporting.StructuredDisclosure, error) {
			return []publicreporting.StructuredDisclosure{
				covR2ValidDisclosure(companyID, query, "A", "IFRS 9", "v1", "USD"),
				covR2ValidDisclosure(companyID, query, "B", "IFRS 7", "v1", "USD"),
				covR2ValidDisclosure(companyID, query, "A", "IFRS 7", "v2", "USD"),
				covR2ValidDisclosure(companyID, query, "A", "IFRS 7", "v1", "USD"),
				covR2ValidDisclosure(companyID, query, "A", "IFRS 7", "v1", "EUR"),
			}, nil
		}),
	})
	if err != nil {
		t.Fatal(err)
	}
	results, err := sortRegistry.GetDisclosures(context.Background(), query)
	if err != nil || len(results) != 5 {
		t.Fatalf("sorted disclosures = %d, %v", len(results), err)
	}
	if results[0].Currency != "EUR" || results[1].Currency != "USD" ||
		results[2].Version != "v2" || results[3].Code != "B" ||
		results[4].StandardReference != "IFRS 9" {
		t.Fatalf("sort order = %+v", results)
	}
}

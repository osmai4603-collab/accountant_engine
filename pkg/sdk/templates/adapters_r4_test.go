package templates_test

import (
	"testing"

	"github.com/osmai4603-collab/accountant_engine/pkg/api/v1/events"
	"github.com/osmai4603-collab/accountant_engine/pkg/sdk/templates"
)

func TestR4SectorAdaptersExposeRules(t *testing.T) {
	retailRule := events.PostingRule{
		RuleID: "r-rule", EventType: "retail.sale", JournalCode: "RETAIL",
		DebitAccountCode: "1000", CreditAccountCode: "4000",
		DescriptionTemplate: "Sale {{.EventID}}",
	}
	agriRule := events.PostingRule{
		RuleID: "a-rule", EventType: "agriculture.harvest", JournalCode: "AG",
		DebitAccountCode: "1500", CreditAccountCode: "5000",
	}
	saasRule := events.PostingRule{
		RuleID: "s-rule", EventType: "saas.charge", JournalCode: "SAAS",
		DebitAccountCode: "1100", CreditAccountCode: "4000",
	}

	retail, err := templates.NewRetailAdapter(map[templates.RetailEffect]events.PostingRule{
		templates.RetailSale: retailRule,
	})
	if err != nil {
		t.Fatal(err)
	}
	agriculture, err := templates.NewAgricultureAdapter(map[templates.AgricultureEffect]events.PostingRule{
		templates.AgricultureHarvest: agriRule,
	})
	if err != nil {
		t.Fatal(err)
	}
	saas, err := templates.NewSaaSAdapter(map[templates.SaaSEffect]events.PostingRule{
		templates.SaaSSubscriptionCharge: saasRule,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name  string
		rules []events.PostingRule
		want  events.PostingRule
	}{
		{"retail", retail.Rules(), retailRule},
		{"agriculture", agriculture.Rules(), agriRule},
		{"saas", saas.Rules(), saasRule},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.rules) != 1 || tc.rules[0] != tc.want {
				t.Fatalf("Rules() = %+v, want [%+v]", tc.rules, tc.want)
			}
		})
	}

	// adapter.rules() builds a fresh slice; mutation must not leak back.
	got := retail.Rules()
	got[0].EventType = "mutated"
	if again := retail.Rules(); again[0].EventType != retailRule.EventType {
		t.Fatalf("Rules() leaked mutable state: %+v", again)
	}
}

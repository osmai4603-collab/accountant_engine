package bank_parsers

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestCAMT053ParserCoverageBranches(t *testing.T) {
	base := `<?xml version="1.0" encoding="UTF-8"?>
<Document xmlns="urn:iso:std:iso:20022:tech:xsd:camt.053.001.02">
  <BkToCstmrStmt><Stmt>
    <CreDtTm>2026-11-10T09:30:00Z</CreDtTm>
    <Acct><Id><IBAN>SA0380000000608010167519</IBAN></Id></Acct>
    <Bal><Tp><CdOrPrtry><Cd>OPBD</Cd></CdOrPrtry></Tp><Amt Ccy="SAR">1000.00</Amt><CdtDbtInd>CRDT</CdtDbtInd></Bal>
    <Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="SAR">900.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-11-10</Dt></Dt></Bal>
    <Ntry><Amt Ccy="SAR">100.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><ValDt><Dt>2026-11-10</Dt></ValDt><NtryRef>REF1</NtryRef></Ntry>
  </Stmt></BkToCstmrStmt>
</Document>`

	t.Run("multiple opening balances", func(t *testing.T) {
		input := strings.Replace(base, `<Ntry>`, `<Bal><Tp><CdOrPrtry><Cd>PRCD</Cd></CdOrPrtry></Tp><Amt Ccy="SAR">1.00</Amt><CdtDbtInd>CRDT</CdtDbtInd></Bal><Ntry>`, 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})

	t.Run("multiple closing balances", func(t *testing.T) {
		input := strings.Replace(base, `<Ntry>`, `<Bal><Tp><CdOrPrtry><Cd>CLAV</Cd></CdOrPrtry></Tp><Amt Ccy="SAR">1.00</Amt><CdtDbtInd>CRDT</CdtDbtInd></Bal><Ntry>`, 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})

	t.Run("balance currency mismatch", func(t *testing.T) {
		input := strings.Replace(base, `<Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="SAR">900.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-11-10</Dt></Dt></Bal>`,
			`<Bal><Tp><CdOrPrtry><Cd>CLBD</Cd></CdOrPrtry></Tp><Amt Ccy="USD">900.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-11-10</Dt></Dt></Bal>`, 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})

	t.Run("missing required balances", func(t *testing.T) {
		input := strings.Replace(base, `<Bal><Tp><CdOrPrtry><Cd>OPBD</Cd></CdOrPrtry></Tp><Amt Ccy="SAR">1000.00</Amt><CdtDbtInd>CRDT</CdtDbtInd></Bal>`, "", 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})

	t.Run("invalid balance amount", func(t *testing.T) {
		input := strings.Replace(base, `<Amt Ccy="SAR">1000.00</Amt>`, `<Amt Ccy="SAR">-1.00</Amt>`, 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})

	t.Run("invalid currency length", func(t *testing.T) {
		input := strings.Replace(base, `<Amt Ccy="SAR">1000.00</Amt>`, `<Amt Ccy="SA">1000.00</Amt>`, 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})

	t.Run("invalid creation date", func(t *testing.T) {
		input := strings.Replace(base, `<CreDtTm>2026-11-10T09:30:00Z</CreDtTm>`, `<CreDtTm>bad-date</CreDtTm>`, 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})

	t.Run("missing entry date", func(t *testing.T) {
		input := strings.Replace(base, `<ValDt><Dt>2026-11-10</Dt></ValDt>`, "", 1)
		_, err := (CAMT053Parser{}).Parse([]byte(input))
		if !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})

	t.Run("entry uses booking datetime and acct ref and remittance", func(t *testing.T) {
		input := `<?xml version="1.0" encoding="UTF-8"?>
<Document><BkToCstmrStmt><Stmt>
  <Acct><Id><Othr><Id>ACC-1</Id></Othr></Id></Acct>
  <Bal><Tp><Cd>OPBD</Cd></Tp><Amt Ccy="SAR">100.00</Amt><CdtDbtInd>CRDT</CdtDbtInd></Bal>
  <Bal><Tp><Cd>CLBD</Cd></Tp><Amt Ccy="SAR">90.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><Dt><DtTm>2026-11-10T00:00:00Z</DtTm></Dt></Bal>
  <Ntry><Amt Ccy="SAR">10.00</Amt><CdtDbtInd>DBIT</CdtDbtInd>
    <BookgDt><DtTm>2026-11-09T00:00:00Z</DtTm></BookgDt>
    <AcctSvcrRef>ACCTREF</AcctSvcrRef>
    <NtryDtls><TxDtls><Refs><InstrId>INSTR</InstrId></Refs><RmtInf><Ustrd>Line 1</Ustrd><Ustrd>Line 2</Ustrd></RmtInf></TxDtls></NtryDtls>
    <Chrgs><Rcrd><Amt Ccy="SAR">0.50</Amt></Rcrd></Chrgs>
  </Ntry>
</Stmt></BkToCstmrStmt></Document>`
		stmt, err := (CAMT053Parser{}).Parse([]byte(input))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if stmt.AccountIBAN != "ACC-1" {
			t.Fatalf("account = %q", stmt.AccountIBAN)
		}
		if !stmt.ClosingBalance.Equal(decimal.NewFromInt(-90)) {
			t.Fatalf("closing = %s", stmt.ClosingBalance)
		}
		if stmt.StatementDate.Format(time.RFC3339) != "2026-11-10T00:00:00Z" {
			t.Fatalf("statement date = %s", stmt.StatementDate)
		}
		tx := stmt.Transactions[0]
		if tx.ReferenceNumber != "ACCTREF" || tx.Description != "Line 1 Line 2" {
			t.Fatalf("tx = %+v", tx)
		}
		if !tx.BankFee.Equal(decimal.RequireFromString("0.5")) {
			t.Fatalf("fee = %s", tx.BankFee)
		}
	})

	t.Run("entry ref falls back to endtoend and instrid", func(t *testing.T) {
		input := `<?xml version="1.0" encoding="UTF-8"?>
<Document><BkToCstmrStmt><Stmt>
  <Acct><Id><IBAN>ACC</IBAN></Id></Acct>
  <Bal><Tp><Cd>OPBD</Cd></Tp><Amt Ccy="SAR">10.00</Amt><CdtDbtInd>CRDT</CdtDbtInd></Bal>
  <Bal><Tp><Cd>CLBD</Cd></Tp><Amt Ccy="SAR">10.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><Dt><Dt>2026-11-10</Dt></Dt></Bal>
  <Ntry><Amt Ccy="SAR">1.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><ValDt><Dt>2026-11-10</Dt></ValDt>
    <NtryDtls><TxDtls><Refs><EndToEndId>E2E</EndToEndId></Refs></TxDtls></NtryDtls>
  </Ntry>
  <Ntry><Amt Ccy="SAR">1.00</Amt><CdtDbtInd>CRDT</CdtDbtInd><ValDt><Dt>2026-11-10</Dt></ValDt>
    <NtryDtls><TxDtls><Refs><InstrId>INST</InstrId></Refs></TxDtls></NtryDtls>
  </Ntry>
</Stmt></BkToCstmrStmt></Document>`
		stmt, err := (CAMT053Parser{}).Parse([]byte(input))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if stmt.Transactions[0].ReferenceNumber != "E2E" || stmt.Transactions[1].ReferenceNumber != "INST" {
			t.Fatalf("refs = %+v", stmt.Transactions)
		}
	})

	t.Run("invalid entry amount and charge amount", func(t *testing.T) {
		badEntry := strings.Replace(base, `<Ntry><Amt Ccy="SAR">100.00</Amt><CdtDbtInd>DBIT</CdtDbtInd><ValDt><Dt>2026-11-10</Dt></ValDt><NtryRef>REF1</NtryRef></Ntry>`,
			`<Ntry><Amt Ccy="SAR">bad</Amt><CdtDbtInd>DBIT</CdtDbtInd><ValDt><Dt>2026-11-10</Dt></ValDt></Ntry>`, 1)
		if _, err := (CAMT053Parser{}).Parse([]byte(badEntry)); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
		badCharge := strings.Replace(base, `</Ntry>`, `<Chrgs><Rcrd><Amt Ccy="SAR">bad</Amt></Rcrd></Chrgs></Ntry>`, 1)
		if _, err := (CAMT053Parser{}).Parse([]byte(badCharge)); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})

	t.Run("invalid balance/closing date and statement count", func(t *testing.T) {
		badClosingDate := strings.Replace(base, `<Dt><Dt>2026-11-10</Dt></Dt>`, `<Dt><Dt>bad</Dt></Dt>`, 1)
		if _, err := (CAMT053Parser{}).Parse([]byte(badClosingDate)); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
		twoStatements := `<?xml version="1.0"?><Document><BkToCstmrStmt><Stmt></Stmt><Stmt></Stmt></BkToCstmrStmt></Document>`
		if _, err := (CAMT053Parser{}).Parse([]byte(twoStatements)); !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})
}

func TestMT940ParserCoverageBranches(t *testing.T) {
	base := ":20:STATEMENT-1\n:25:SA0380000000608010167519\n:60F:C261109SAR1000,00\n:61:261110D100,50NTRFNONREF//PAY-44\n:86:Supplier payment\n:62F:C261110SAR899,50\n"

	t.Run("malformed balance", func(t *testing.T) {
		_, err := (MT940Parser{}).Parse([]byte(strings.Replace(base, ":60F:C261109SAR1000,00", ":60F:bad", 1)))
		if !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})
	t.Run("mixed currencies", func(t *testing.T) {
		_, err := (MT940Parser{}).Parse([]byte(strings.Replace(base, ":62F:C261110SAR899,50", ":62F:C261110USD899,50", 1)))
		if !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})
	t.Run("multiple opening and closing", func(t *testing.T) {
		if _, err := (MT940Parser{}).Parse([]byte(strings.Replace(base, ":61:", ":60M:C261109SAR1000,00\n:61:", 1))); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
		if _, err := (MT940Parser{}).Parse([]byte(base + ":62M:C261110SAR899,50\n")); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})
	t.Run("transaction before opening and malformed tx", func(t *testing.T) {
		if _, err := (MT940Parser{}).Parse([]byte(":61:261110D100,50NTRF\n:62F:C261110SAR0,00\n")); !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
		if _, err := (MT940Parser{}).Parse([]byte(strings.Replace(base, ":61:261110D100,50NTRFNONREF//PAY-44", ":61:bad", 1))); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})
	t.Run("invalid amount and date", func(t *testing.T) {
		if _, err := (MT940Parser{}).Parse([]byte(strings.Replace(base, "100,50", "-1,00", 1))); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
		if _, err := (MT940Parser{}).Parse([]byte(strings.Replace(base, "261110D", "26113AD", 1))); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
		if _, err := parseMT940Date("2611"); !errors.Is(err, ErrUnsupportedData) {
			t.Fatalf("expected unsupported data, got %v", err)
		}
	})
	t.Run("fees and multiline description", func(t *testing.T) {
		input := ":25:ACC\n:60F:C261109SAR1000,00\n:61:261110D1,00NCHG//FEE1\n:86:first line\n:86:second line\n:62F:C261110SAR999,00\n"
		stmt, err := (MT940Parser{}).Parse([]byte(input))
		if err != nil {
			t.Fatalf("parse: %v", err)
		}
		if !stmt.Transactions[0].BankFee.Equal(decimal.NewFromInt(1)) {
			t.Fatalf("fee = %s", stmt.Transactions[0].BankFee)
		}
		if stmt.Transactions[0].Description != "first line second line" {
			t.Fatalf("desc = %q", stmt.Transactions[0].Description)
		}
	})
	t.Run("missing required balances", func(t *testing.T) {
		if _, err := (MT940Parser{}).Parse([]byte(":25:ACC\n:60F:C261109SAR1000,00\n")); !errors.Is(err, ErrInvalidStatement) {
			t.Fatalf("expected invalid statement, got %v", err)
		}
	})
}

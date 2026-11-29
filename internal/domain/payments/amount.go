package payments

import (
	"database/sql/driver"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"

	apperrors "github.com/guliangiam/guliangiam/internal/platform/errors"
)

const (
	// AmountScale matches every commerce DECIMAL(19,4) column. Amounts are
	// calculated in these integer units, never with binary floating point.
	AmountScale int64 = 10_000
	// MaxAmountUnits keeps every four-decimal value exactly round-trippable
	// through both JSON number and JavaScript Number. It is deliberately below
	// the point where a float64 step exceeds one ten-thousandth.
	MaxAmountUnits int64 = 99_999_999_999_999
)

// Amount is an exact DECIMAL(19,4) value in ten-thousandth units. Domain and API
// projections remain float64 for wire compatibility; calculations and database
// boundaries use Amount instead.
type Amount int64

func ParseAmount(value float64) (Amount, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, invalidAmount("amount must be finite")
	}
	return ParseAmountString(strconv.FormatFloat(value, 'f', -1, 64))
}

var decimalPattern = regexp.MustCompile(`^[+-]?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?\d+)?$`)

func ParseAmountString(value string) (Amount, error) {
	text := strings.TrimSpace(value)
	if text == "" || !decimalPattern.MatchString(text) {
		return 0, invalidAmount("amount must be a decimal number")
	}
	rational, ok := new(big.Rat).SetString(text)
	if !ok {
		return 0, invalidAmount("amount must be a decimal number")
	}
	scaled := new(big.Rat).Mul(rational, big.NewRat(AmountScale, 1))
	if !scaled.IsInt() || !scaled.Num().IsInt64() {
		return 0, invalidAmount("amount must have at most four decimal places")
	}
	units := scaled.Num().Int64()
	if units > MaxAmountUnits || units < -MaxAmountUnits {
		return 0, invalidAmount("amount exceeds the JSON number precision boundary")
	}
	return Amount(units), nil
}

func invalidAmount(message string) error {
	return apperrors.NewInvalidArgument(message)
}

func (a Amount) Float64() float64 {
	return float64(a) / float64(AmountScale)
}

func (a Amount) String() string {
	negative := a < 0
	units := int64(a)
	if negative {
		units = -units
	}
	whole, fraction := units/AmountScale, units%AmountScale
	if fraction == 0 {
		return fmt.Sprintf("%s%d", sign(negative), whole)
	}
	return fmt.Sprintf("%s%d.%04d", sign(negative), whole, fraction)
}

func sign(negative bool) string {
	if negative {
		return "-"
	}
	return ""
}

func FormatAmount(value float64) (string, error) {
	amount, err := ParseAmount(value)
	if err != nil {
		return "", err
	}
	return amount.String(), nil
}

func AddAmounts(a, b float64) (float64, error) {
	left, err := ParseAmount(a)
	if err != nil {
		return 0, err
	}
	right, err := ParseAmount(b)
	if err != nil {
		return 0, err
	}
	result, err := checkedAmount(left + right)
	if err != nil {
		return 0, err
	}
	return result.Float64(), nil
}

func SubtractAmounts(a, b float64) (float64, error) {
	left, err := ParseAmount(a)
	if err != nil {
		return 0, err
	}
	right, err := ParseAmount(b)
	if err != nil {
		return 0, err
	}
	result, err := checkedAmount(left - right)
	if err != nil {
		return 0, err
	}
	return result.Float64(), nil
}

func AmountsEqual(a, b float64) bool {
	left, leftErr := ParseAmount(a)
	right, rightErr := ParseAmount(b)
	return leftErr == nil && rightErr == nil && left == right
}

func checkedAmount(units Amount) (Amount, error) {
	if units > Amount(MaxAmountUnits) || units < Amount(-MaxAmountUnits) {
		return 0, invalidAmount("amount exceeds the JSON number precision boundary")
	}
	return units, nil
}

// CompareAmounts returns -1, 0 or 1. Invalid amounts return an error rather
// than being silently rounded into a refund or callback decision.
func CompareAmounts(a, b float64) (int, error) {
	left, err := ParseAmount(a)
	if err != nil {
		return 0, err
	}
	right, err := ParseAmount(b)
	if err != nil {
		return 0, err
	}
	switch {
	case left < right:
		return -1, nil
	case left > right:
		return 1, nil
	default:
		return 0, nil
	}
}

// NullableAmount maps a nullable DECIMAL column without routing its value
// through float64 while the database/sql scanner owns it.
type NullableAmount struct {
	Amount Amount
	Valid  bool
}

func (a *NullableAmount) Scan(value any) error {
	if value == nil {
		*a = NullableAmount{}
		return nil
	}
	var parsed Amount
	if err := parsed.Scan(value); err != nil {
		return err
	}
	*a = NullableAmount{Amount: parsed, Valid: true}
	return nil
}

func (a NullableAmount) Value() (driver.Value, error) {
	if !a.Valid {
		return nil, nil
	}
	return a.Amount.Value()
}

func NewNullableAmount(value *float64) (NullableAmount, error) {
	if value == nil {
		return NullableAmount{}, nil
	}
	parsed, err := ParseAmount(*value)
	if err != nil {
		return NullableAmount{}, err
	}
	return NullableAmount{Amount: parsed, Valid: true}, nil
}

func (a NullableAmount) Float64Pointer() *float64 {
	if !a.Valid {
		return nil
	}
	value := a.Amount.Float64()
	return &value
}

// Scan accepts the decimal text returned by PostgreSQL/MySQL while retaining
// compatibility with database/sql drivers that expose numeric values as int64
// or float64.
func (a *Amount) Scan(value any) error {
	var text string
	switch typed := value.(type) {
	case string:
		text = typed
	case []byte:
		text = string(typed)
	case int64:
		text = strconv.FormatInt(typed, 10)
	case float64:
		var err error
		text, err = FormatAmount(typed)
		if err != nil {
			return err
		}
	default:
		return invalidAmount("unsupported decimal database value")
	}
	parsed, err := ParseAmountString(text)
	if err != nil {
		return err
	}
	*a = parsed
	return nil
}

// Value binds canonical decimal text, avoiding a binary-float approximation at
// the SQL driver boundary.
func (a Amount) Value() (driver.Value, error) {
	return a.String(), nil
}

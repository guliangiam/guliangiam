package organizations

// validationMeta is the concrete carrier for the structured metadata attached
// to organization validation errors. Only attributes explicitly set through
// the chain are materialized by Meta, so every validation site keeps the exact
// key set and the original Go dynamic value types of the former ad-hoc map
// literal; keys absent from a site stay absent from the resulting map and JSON
// body. ValueAny/Min stay at the dynamic boundary because policy payload values
// and numeric bounds arrive as mixed int/float64/bool/string kinds.
type validationMeta struct {
	field    string
	hasField bool

	index    int
	hasIndex bool

	valueString    string
	hasValueString bool
	valueAny       any
	hasValueAny    bool

	format     string
	hasFormat  bool
	allowed    []string
	hasAllowed bool

	countryCode    string
	hasCountryCode bool
	language       string
	hasLanguage    bool
	name           string
	hasName        bool
	reason         string
	hasReason      bool
	expected       string
	hasExpected    bool

	minLength    float64
	hasMinLength bool
	min          any
	hasMin       bool
	maxFloat     float64
	hasMaxFloat  bool
}

func newValidationMeta() *validationMeta {
	return &validationMeta{}
}

func (b *validationMeta) Field(value string) *validationMeta {
	b.field = value
	b.hasField = true
	return b
}

func (b *validationMeta) Index(value int) *validationMeta {
	b.index = value
	b.hasIndex = true
	return b
}

func (b *validationMeta) ValueString(value string) *validationMeta {
	b.valueString = value
	b.hasValueString = true
	return b
}

// ValueAny preserves the exact dynamic type of a decoded policy payload value.
func (b *validationMeta) ValueAny(value any) *validationMeta {
	b.valueAny = value
	b.hasValueAny = true
	return b
}

func (b *validationMeta) Format(value string) *validationMeta {
	b.format = value
	b.hasFormat = true
	return b
}

func (b *validationMeta) Allowed(value []string) *validationMeta {
	b.allowed = value
	b.hasAllowed = true
	return b
}

func (b *validationMeta) CountryCode(value string) *validationMeta {
	b.countryCode = value
	b.hasCountryCode = true
	return b
}

func (b *validationMeta) Language(value string) *validationMeta {
	b.language = value
	b.hasLanguage = true
	return b
}

func (b *validationMeta) Name(value string) *validationMeta {
	b.name = value
	b.hasName = true
	return b
}

func (b *validationMeta) Reason(value string) *validationMeta {
	b.reason = value
	b.hasReason = true
	return b
}

func (b *validationMeta) Expected(value string) *validationMeta {
	b.expected = value
	b.hasExpected = true
	return b
}

func (b *validationMeta) MinLength(value float64) *validationMeta {
	b.minLength = value
	b.hasMinLength = true
	return b
}

// Min preserves the concrete numeric kind of the bound (int literal vs float64
// policy bound), which tests compare with strict equality.
func (b *validationMeta) Min(value any) *validationMeta {
	b.min = value
	b.hasMin = true
	return b
}

func (b *validationMeta) MaxFloat(value float64) *validationMeta {
	b.maxFloat = value
	b.hasMaxFloat = true
	return b
}

// Meta materializes the metadata map at the apperrors boundary.
func (b *validationMeta) Meta() map[string]any {
	meta := map[string]any{}
	if b.hasField {
		meta[metaKeyField] = b.field
	}
	if b.hasIndex {
		meta[metaKeyIndex] = b.index
	}
	if b.hasValueString {
		meta[metaKeyValue] = b.valueString
	}
	if b.hasValueAny {
		meta[metaKeyValue] = b.valueAny
	}
	if b.hasFormat {
		meta[metaKeyFormat] = b.format
	}
	if b.hasAllowed {
		meta["allowed"] = b.allowed
	}
	if b.hasCountryCode {
		meta["countryCode"] = b.countryCode
	}
	if b.hasLanguage {
		meta["language"] = b.language
	}
	if b.hasName {
		meta["name"] = b.name
	}
	if b.hasReason {
		meta["reason"] = b.reason
	}
	if b.hasExpected {
		meta["expected"] = b.expected
	}
	if b.hasMinLength {
		meta["minLength"] = b.minLength
	}
	if b.hasMin {
		meta["min"] = b.min
	}
	if b.hasMaxFloat {
		meta["max"] = b.maxFloat
	}
	return meta
}

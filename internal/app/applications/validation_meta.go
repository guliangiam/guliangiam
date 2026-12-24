package applications

// validationMeta is the concrete carrier for the structured metadata attached
// to application validation errors. Only attributes explicitly set through the
// chain are materialized by Meta, so every validation site keeps the exact key
// set and the original Go dynamic value types of the former ad-hoc map literal;
// keys absent from a site stay absent from the resulting map and JSON body.
type validationMeta struct {
	field    string
	hasField bool

	index    int
	hasIndex bool

	valueString     string
	hasValueString  bool
	valueInt        int
	hasValueInt     bool
	valueStrings    []string
	hasValueStrings bool

	format     string
	hasFormat  bool
	max        int
	hasMax     bool
	min        int
	hasMin     bool
	allowed    []string
	hasAllowed bool
	rule       string
	hasRule    bool

	duplicateOf    int
	hasDuplicateOf bool
	scope          string
	hasScope       bool
	grantType      string
	hasGrantType   bool
	providerID     string
	hasProviderID  bool
	expected       string
	hasExpected    bool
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

// ValueString records a string-valued "value" attribute.
func (b *validationMeta) ValueString(value string) *validationMeta {
	b.valueString = value
	b.hasValueString = true
	return b
}

// ValueInt records an int-valued "value" attribute (lengths, rune counts).
func (b *validationMeta) ValueInt(value int) *validationMeta {
	b.valueInt = value
	b.hasValueInt = true
	return b
}

// ValueStrings records a []string-valued "value" attribute.
func (b *validationMeta) ValueStrings(value []string) *validationMeta {
	b.valueStrings = value
	b.hasValueStrings = true
	return b
}

func (b *validationMeta) Format(value string) *validationMeta {
	b.format = value
	b.hasFormat = true
	return b
}

func (b *validationMeta) Max(value int) *validationMeta {
	b.max = value
	b.hasMax = true
	return b
}

func (b *validationMeta) Min(value int) *validationMeta {
	b.min = value
	b.hasMin = true
	return b
}

func (b *validationMeta) Allowed(value []string) *validationMeta {
	b.allowed = value
	b.hasAllowed = true
	return b
}

func (b *validationMeta) Rule(value string) *validationMeta {
	b.rule = value
	b.hasRule = true
	return b
}

func (b *validationMeta) DuplicateOf(value int) *validationMeta {
	b.duplicateOf = value
	b.hasDuplicateOf = true
	return b
}

func (b *validationMeta) Scope(value string) *validationMeta {
	b.scope = value
	b.hasScope = true
	return b
}

func (b *validationMeta) GrantType(value string) *validationMeta {
	b.grantType = value
	b.hasGrantType = true
	return b
}

func (b *validationMeta) ProviderID(value string) *validationMeta {
	b.providerID = value
	b.hasProviderID = true
	return b
}

func (b *validationMeta) Expected(value string) *validationMeta {
	b.expected = value
	b.hasExpected = true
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
	if b.hasValueInt {
		meta[metaKeyValue] = b.valueInt
	}
	if b.hasValueStrings {
		meta[metaKeyValue] = b.valueStrings
	}
	if b.hasFormat {
		meta[metaKeyFormat] = b.format
	}
	if b.hasMax {
		meta[metaKeyMax] = b.max
	}
	if b.hasMin {
		meta[metaKeyMin] = b.min
	}
	if b.hasAllowed {
		meta[metaKeyAllowed] = b.allowed
	}
	if b.hasRule {
		meta[metaKeyRule] = b.rule
	}
	if b.hasDuplicateOf {
		meta[metaKeyDuplicateOf] = b.duplicateOf
	}
	if b.hasScope {
		meta["scope"] = b.scope
	}
	if b.hasGrantType {
		meta["grantType"] = b.grantType
	}
	if b.hasProviderID {
		meta["providerId"] = b.providerID
	}
	if b.hasExpected {
		meta["expected"] = b.expected
	}
	return meta
}

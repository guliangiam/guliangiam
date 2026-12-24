package providers

// validationMeta is the concrete carrier for the structured metadata attached
// to provider validation errors. Only attributes explicitly set through the
// chain are materialized by Meta, so every validation site keeps the exact key
// set and the original Go dynamic value types of the former ad-hoc map literal;
// keys absent from a site stay absent from the resulting map and JSON body.
type validationMeta struct {
	field    string
	hasField bool

	index    int
	hasIndex bool

	valueString    string
	hasValueString bool
	valueInt       int
	hasValueInt    bool

	format      string
	hasFormat   bool
	max         int
	hasMax      bool
	allowed     []string
	hasAllowed  bool
	expected    string
	hasExpected bool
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

// ValueInt records an int-valued "value" attribute (rune counts, entry counts).
func (b *validationMeta) ValueInt(value int) *validationMeta {
	b.valueInt = value
	b.hasValueInt = true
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

func (b *validationMeta) Allowed(value []string) *validationMeta {
	b.allowed = value
	b.hasAllowed = true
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
	if b.hasFormat {
		meta[metaKeyFormat] = b.format
	}
	if b.hasMax {
		meta[metaKeyMax] = b.max
	}
	if b.hasAllowed {
		meta[metaKeyAllowed] = b.allowed
	}
	if b.hasExpected {
		meta["expected"] = b.expected
	}
	return meta
}

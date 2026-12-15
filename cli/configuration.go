package cli

import "unsafe"

// bindConfigurationStorage establishes the exact relationship between one
// command configuration object and one destination storage pointer while both
// types are statically known. Runtime operations reuse only this captured
// relationship; they never rediscover fields by reflection, names, or Go type.
func bindConfigurationStorage[C, T any](configuration *C, storage *T) (configurationBinding, bool) {
	if configuration == nil {
		return configurationBinding{}, false
	}
	if storage == nil {
		return configurationBinding{}, false
	}
	base := uintptr(unsafe.Pointer(configuration))
	address := uintptr(unsafe.Pointer(storage))
	configurationSize := unsafe.Sizeof(*configuration)
	valueSize := unsafe.Sizeof(*storage)
	if address < base {
		return configurationBinding{}, false
	}
	offset := address - base
	// A positive-sized configuration owns byte offsets [0,size). Go may place
	// a trailing zero-sized field at an address inside the padded object, but a
	// one-past pointer is never an owned storage location. A zero-sized
	// configuration has only offset zero.
	if configurationSize == 0 {
		if offset != 0 || valueSize != 0 {
			return configurationBinding{}, false
		}
	} else {
		if offset >= configurationSize {
			return configurationBinding{}, false
		}
		if valueSize > configurationSize-offset {
			return configurationBinding{}, false
		}
	}
	var zero T
	acceptNil := any(zero) == nil
	decodeValue := func(value any) (T, bool) {
		typed, ok := value.(T)
		if ok {
			return typed, true
		}
		if value == nil && acceptNil {
			return zero, true
		}
		return zero, false
	}
	read := func(raw any) (any, bool) {
		config, ok := raw.(*C)
		if !ok {
			return nil, false
		}
		if config == nil {
			return nil, false
		}
		field := (*T)(unsafe.Add(unsafe.Pointer(config), offset))
		return *field, true
	}
	acceptConfiguration := func(raw any) bool {
		config, ok := raw.(*C)
		if !ok {
			return false
		}
		return config != nil
	}
	acceptValue := func(value any) bool {
		_, valueOK := decodeValue(value)
		return valueOK
	}
	write := func(raw, value any) bool {
		config, ok := raw.(*C)
		if !ok {
			return false
		}
		if config == nil {
			return false
		}
		typed, valueOK := decodeValue(value)
		if !valueOK {
			return false
		}
		field := (*T)(unsafe.Add(unsafe.Pointer(config), offset))
		*field = typed
		return true
	}
	binding := configurationBinding{
		read:                read,
		acceptConfiguration: acceptConfiguration,
		acceptValue:         acceptValue,
		write:               write,
		offset:              offset,
		size:                valueSize,
	}
	return binding, true
}

// configurationBinding is the immutable erased form of one typed destination
// storage relationship established by the public authoring facade. It does not
// discover identity or storage at runtime; it can only read or write the exact
// relationship that was proven while both command configuration and destination
// types were statically known.
type configurationBinding struct {
	read                func(any) (any, bool)
	acceptConfiguration func(any) bool
	acceptValue         func(any) bool
	write               func(any, any) bool
	offset              uintptr
	size                uintptr
}

func (b configurationBinding) Valid() bool {
	if b.read == nil {
		return false
	}
	return b.write != nil
}

func (b configurationBinding) Read(configuration any) (any, bool) {
	if !b.Valid() {
		return nil, false
	}
	return b.read(configuration)
}

func (b configurationBinding) Accepts(configuration, value any) bool {
	if !b.Valid() {
		return false
	}
	if b.acceptConfiguration == nil {
		return false
	}
	if !b.acceptConfiguration(configuration) {
		return false
	}
	if b.acceptValue == nil {
		return false
	}
	return b.acceptValue(value)
}

// AcceptsValue checks only the accepted destination type. A staged supply
// already proved its exact command and storage relationship and needs no
// separate configuration object to validate its returned value.
func (b configurationBinding) AcceptsValue(value any) bool {
	if !b.Valid() {
		return false
	}
	if b.acceptValue == nil {
		return false
	}
	return b.acceptValue(value)
}

func (b configurationBinding) Write(configuration, value any) bool {
	if !b.Valid() {
		return false
	}
	return b.write(configuration, value)
}

func (b configurationBinding) overlaps(other configurationBinding) bool {
	if !b.Valid() {
		return false
	}
	if !other.Valid() {
		return false
	}
	if b.size == 0 || other.size == 0 {
		return b.offset == other.offset
	}
	return b.offset < other.offset+other.size && other.offset < b.offset+b.size
}

// semanticCommandConfiguration freezes the exact typed configuration allocator for one
// canonical command scope after the public generic relationship is established.
type semanticCommandConfiguration struct {
	new func() any
}

func acceptCommandConfiguration(newConfiguration func() any) *semanticCommandConfiguration {
	if newConfiguration == nil {
		panic("semantic: invalid command configuration")
	}
	configuration := &semanticCommandConfiguration{
		new: newConfiguration,
	}
	return configuration
}

package sys

import "unsafe"

func uintptrOf(p *uintptr) uintptr  { return uintptr(unsafe.Pointer(p)) }
func uintptrOf32(p *uint32) uintptr { return uintptr(unsafe.Pointer(p)) }

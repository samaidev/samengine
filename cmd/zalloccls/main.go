package main

// Find out which size classes the allocations in a.push(i) fall into.
// Each class hints at the source: 48B = a value slice header + one Value,
// 96B/128B = frames or maps, etc.

import (
	"fmt"
	"runtime"

	"github.com/samaidev/samengine/pkg/vm"
)

func run(label, src string) {
	var a, b runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&a)
	v := vm.New()
	if _, err := v.Run(src); err != nil {
		fmt.Println("err:", err)
	}
	runtime.ReadMemStats(&b)

	fmt.Printf("=== %s   allocs=%d bytes=%d\n", label, b.Mallocs-a.Mallocs, b.TotalAlloc-a.TotalAlloc)
	// print the size classes that grew most
	type row struct{ size uint32; count uint64 }
	var rows []row
	for i := range b.BySize {
		dc := b.BySize[i].Mallocs - a.BySize[i].Mallocs
		if dc > 0 {
			rows = append(rows, row{b.BySize[i].Size, dc})
		}
	}
	// simple: print all non-zero, sorted descending by count
	for i := 0; i < len(rows); i++ {
		for j := i + 1; j < len(rows); j++ {
			if rows[j].count > rows[i].count {
				rows[i], rows[j] = rows[j], rows[i]
			}
		}
	}
	for i, r := range rows {
		if i >= 8 {
			break
		}
		fmt.Printf("   size %4d B : %8d allocs\n", r.size, r.count)
	}
	fmt.Println()
}

func main() {
	run("a.push(i) 50k", `var a=[]; for(var i=0;i<50000;i++){ a.push(i) } a.length`)
	run("a[i]=i 50k", `var a=[]; for(var i=0;i<50000;i++){ a[i]=i } a.length`)
	run("arr literal push", `var a=[]; for(var i=0;i<50000;i++){ a[a.length]=i } a.length`)
}
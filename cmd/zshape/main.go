package main

import (
	"fmt"
	"time"

	"github.com/samaidev/samengine/pkg/value"
)

func main() {
	const n = 200000
	keys := []string{"a", "b"}

	// 1. bare object allocation
	t := time.Now()
	for i := 0; i < n; i++ {
		_ = value.NewObjectLiteral(2)
	}
	fmt.Printf("NewObjectLiteral only   %7.1f ns/op\n", float64(time.Since(t).Nanoseconds())/n)

	// 2. allocation + shape walk (what the interpreter does)
	t = time.Now()
	for i := 0; i < n; i++ {
		o := value.NewObjectLiteral(2)
		for _, k := range keys {
			o.HiddenClass = o.HiddenClass.AddProperty(k)
			o.Slots = append(o.Slots, value.Undefined())
		}
	}
	fmt.Printf("+ shape walk            %7.1f ns/op\n", float64(time.Since(t).Nanoseconds())/n)

	// 3. allocation + shape walk + two slot writes (OP_INIT_PROP)
	t = time.Now()
	for i := 0; i < n; i++ {
		o := value.NewObjectLiteral(2)
		for _, k := range keys {
			o.HiddenClass = o.HiddenClass.AddProperty(k)
			o.Slots = append(o.Slots, value.Undefined())
		}
		for j, k := range keys {
			if slot := o.HiddenClass.SlotFor(k); slot >= 0 {
				o.Slots[slot] = value.Number(float64(j))
			}
		}
	}
	fmt.Printf("+ 2 SlotFor + writes    %7.1f ns/op\n", float64(time.Since(t).Nanoseconds())/n)
}

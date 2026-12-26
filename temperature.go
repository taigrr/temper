package temper

import "fmt"

// Temperature is a temperature reading in degrees Celsius.
type Temperature float64

// Celsius returns the temperature in degrees Celsius.
func (t Temperature) Celsius() float64 {
	return float64(t)
}

// Fahrenheit returns the temperature in degrees Fahrenheit.
func (t Temperature) Fahrenheit() float64 {
	return float64(t)*9/5 + 32
}

// String formats the temperature in Celsius, e.g. "22.00°C".
func (t Temperature) String() string {
	return fmt.Sprintf("%.2f°C", t.Celsius())
}

package sistem

import "testing"

// Hanya membaca status radio komputer ini (tidak mengubah apa pun).
func TestBacaRadio(t *testing.T) {
	ada, nyala, err := Bluetooth()
	t.Logf("Bluetooth: ada=%v nyala=%v err=%v", ada, nyala, err)
	t.Logf("WiFi: %+v", WiFi())
}

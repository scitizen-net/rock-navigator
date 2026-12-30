package main

var displayLanguage = kernel32.NewProc("GetUserDefaultUILanguage")

func systemLanguage() string {
	id, _, _ := displayLanguage.Call()
	return map[uintptr]string{0x19: "ru", 0x22: "uk"}[id&0x3ff]
}

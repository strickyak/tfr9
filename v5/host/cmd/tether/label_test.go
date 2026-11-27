package main

import (
	"strings"
	"testing"
)

func TestValidateLabelString(t *testing.T) {
	valid := []string{
		"p=1,b=tfr9,v=911h,mhz=250,id=uks",
		"p=1,b=tfr9,v=911h,mhz=250,id=t1,name=MyBoard",
		"p=1,b=centipede,v=32z,mhz=250,name=Vinelix,id=z10",
		"p=1,emptyval=",
	}
	for _, s := range valid {
		if err := ValidateLabelString(s); err != nil {
			t.Errorf("ValidateLabelString(%q) unexpected error: %v", s, err)
		}
	}

	invalid := []string{
		"",
		"b=tfr9,v=911h",
		"p=2,b=tfr9,v=911h",
		"p=1,",
		"p=1,noequals",
		"p=1,=nokey",
		"p=1,a=b=c",
		"p=1,bad=\x00byte",
		"p=1,bad=\xffbyte",
		"p=1,long=" + strings.Repeat("x", 260),
	}
	for _, s := range invalid {
		if err := ValidateLabelString(s); err == nil {
			t.Errorf("ValidateLabelString(%q) expected error, got nil", s)
		}
	}
}

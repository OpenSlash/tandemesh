package domain

import "testing"

func TestValidateSkillFilesRefusesEscapes(t *testing.T) {
	if err := ValidateSkillFiles([]SkillFile{{Path: "scripts/a.py"}}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "../x", "a/../../x", "/etc/passwd", `..\x`, "skill.md", "a/./b"} {
		if ValidateSkillFiles([]SkillFile{{Path: path}}) == nil {
			t.Errorf("%q was accepted", path)
		}
	}
	if ValidateSkillFiles([]SkillFile{{Path: "a", Size: MaxSkillBytes + 1}}) == nil {
		t.Error("a skill that is too big was accepted")
	}
}

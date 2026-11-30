package main

import "strings"

// Check the evidence requested by the checked-in templates. Skills may group
// those prompts under different headings or present them in a different order.
func (r *repository) checkTemplates() []violation {
	var violations []violation
	for _, template := range []struct {
		path, rule, policy string
		prompts            []string
	}{
		{".github/ISSUE_TEMPLATE/work-item.md", "template.issue", issuePolicy, []string{"milestone", "acceptance criteria", "failure"}},
		{".github/PULL_REQUEST_TEMPLATE.md", "template.pull-request", pullRequestPolicy, []string{"issue", "milestone", "verification", "compatibility", "residual risk"}},
	} {
		doc, ok := r.document(template.path)
		if !ok {
			violations = append(violations, violation{path: template.path, line: 1, rule: template.rule, policy: template.policy, message: "template is missing", fix: "restore the checked-in template"})
			continue
		}
		body := strings.ToLower(strings.Join(doc.lines, "\n"))
		if strings.HasPrefix(body, "---\n") {
			_, body, _ = strings.Cut(body[4:], "\n---\n")
		}
		for _, prompt := range template.prompts {
			if !strings.Contains(body, prompt) {
				violations = append(violations, violation{path: template.path, line: 1, rule: template.rule, policy: template.policy, message: "missing prompt for " + quote(prompt), fix: "request this evidence in the template body"})
			}
		}
	}

	return violations
}

package compliance

import (
	"strings"

	"interim-registers/workforce"
)

func init() {
	ruleRegister("ruleDQ015", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			v := strings.TrimSpace(e.BloodGroup)
			if v == "" || workforce.RecognisedBloodGroup(v) {
				return nil, true
			}
			return []workforce.Finding{c.nfEmp(r, e, "", "blood_group", v, "A+, A-, B+, B-, O+, O-, AB+ or AB-", "Blood group "+v+" is not a recognised group. It is printed as written. Correct it in the file if it is a typing error.")}, true
		})
	})
}

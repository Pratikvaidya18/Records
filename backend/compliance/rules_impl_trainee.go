package compliance

import "interim-registers/workforce"

func init() {
	ruleRegister("ruleENG001", func(c *vctx, r *Rule) {
		c.ruleEachEmp(r, func(e *workforce.Employee) ([]workforce.Finding, bool) {
			kind := workforce.TraineeKind(*e)
			if kind == "" {
				return nil, true
			}
			where := e.Designation
			if e.Department != "" {
				if where != "" {
					where += " / "
				}
				where += e.Department
			}
			if where == "" {
				where = e.Nature
			}
			return []workforce.Finding{c.nfEmp(r, e, "", "designation", where, "an employee", kind+" is not part of an ordinary employment register.")}, true
		})
	})
}

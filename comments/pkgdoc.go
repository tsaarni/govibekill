package comments

import "github.com/tsaarni/govibekill"

// pkgDoc reports packages with no package comment or with one in more than
// one file. Test files do not count.
func pkgDoc(p *govibekill.Pass) {
	var names []string
	docs := map[string][]*govibekill.File{}
	first := map[string]*govibekill.File{}
	for _, f := range p.Files {
		if f.Test {
			continue
		}
		name := f.Name.Name
		if first[name] == nil {
			first[name] = f
			names = append(names, name)
		}
		if f.Doc != nil {
			docs[name] = append(docs[name], f)
		}
	}
	for _, name := range names {
		switch d := docs[name]; {
		case len(d) == 0:
			p.Report(first[name].File, "package %s has no package comment", name)
		case len(d) > 1:
			for _, f := range d[1:] {
				p.Report(f.Doc, "package %s has a package comment in more than one file", name)
			}
		}
	}
}

// Methods that implement well-known interfaces. Their doc comment is optional,

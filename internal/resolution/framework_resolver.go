package resolution

type FrameworkDetector interface {
	Detect(repoPath string) (bool, float64)
	Resolve(ref interface{}, store interface{}) (interface{}, error)
}

type FrameworkResolver struct {
	detectors []FrameworkDetector
}

func NewFrameworkResolver() *FrameworkResolver {
	return &FrameworkResolver{
		detectors: []FrameworkDetector{},
	}
}
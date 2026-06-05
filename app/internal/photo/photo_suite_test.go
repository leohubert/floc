package photo

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestPhoto(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Photo Suite")
}

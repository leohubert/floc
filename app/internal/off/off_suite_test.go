package off

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestOFF(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "OFF Suite")
}

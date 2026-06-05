package vlm

import (
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

func TestVLM(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "VLM Suite")
}

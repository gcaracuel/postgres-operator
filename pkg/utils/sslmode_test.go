package utils

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("EnsureSSLMode", func() {
	Context("when the arguments are empty", func() {
		It("adds only the requested sslmode", func() {
			Expect(EnsureSSLMode("", "require")).To(Equal("sslmode=require"))
		})

		It("defaults to require when no mode is given", func() {
			Expect(EnsureSSLMode("TimeZone=Etc/UTC", "")).To(Equal("TimeZone=Etc/UTC sslmode=require"))
		})
	})

	Context("when the arguments already contain an sslmode", func() {
		It("replaces it and keeps the rest of the arguments", func() {
			Expect(EnsureSSLMode("sslmode=disable TimeZone=Etc/UTC", "require")).
				To(Equal("TimeZone=Etc/UTC sslmode=require"))
		})

		It("replaces sslmode wherever it appears", func() {
			Expect(EnsureSSLMode("TimeZone=Etc/UTC sslmode=verify-full application_name=x", "require")).
				To(Equal("TimeZone=Etc/UTC application_name=x sslmode=require"))
		})
	})

	Context("when the arguments are already correct", func() {
		It("is idempotent", func() {
			Expect(EnsureSSLMode("sslmode=require", "require")).To(Equal("sslmode=require"))
		})
	})
})

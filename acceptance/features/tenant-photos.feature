Feature: Tenant photographs of a specific rental
  Scenario: A moderated photograph follows its review and the photographer can remove it
    Given a processed photo is waiting on its tenant's unpublished review
    Then that property has 0 public tenant photos
    When staff approve the tenant photo
    Then that property has 0 public tenant photos
    When the attached review is published
    Then that property has 1 public tenant photos
    When the photographer removes their tenant photo
    Then that property has 0 public tenant photos

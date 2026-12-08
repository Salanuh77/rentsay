Feature: Import reliable public rental records without disrupting tenant searches

  Scenario: An interrupted publisher import resumes after its last committed page
    Given a two-page publisher fails on the second page
    When the worker encounters the temporary failure
    Then only the first property and its checkpoint have been committed
    When the publisher recovers and the import is retried
    Then two properties are indexed and the next full scan is scheduled
    And the successful retry did not download the first page again

  Scenario: An unchanged publication retains both property relationships on refresh
    Given a healthy two-page publisher
    When the worker completes the import
    And the worker refreshes the unchanged source
    Then two properties are indexed and the next full scan is scheduled
    And both cached pages were validated with the publisher
    And exactly two active relationships remain

  Scenario: Missing upstream records retain their historical relationships
    Given a healthy two-page publisher
    When the worker completes the import
    And the publisher removes the second property before the next scan
    Then the remaining property has a current association
    And the withdrawn property still has its historical landlord

  Scenario: Persistent failure stops background retries without publishing partial success
    Given a two-page publisher fails on the second page
    When the worker encounters the temporary failure
    And the final allowed retry also fails
    Then the job is dead-lettered with a resumable checkpoint

  Scenario: Conflicting publisher identifiers across pages cannot overwrite a committed record
    Given a publisher reuses the first property's identifier on the second page
    When the worker encounters the temporary failure
    Then only the first property and its checkpoint have been committed
    And the first address remains unchanged after the identity conflict

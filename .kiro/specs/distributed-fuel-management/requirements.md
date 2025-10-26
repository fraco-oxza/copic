# Requirements Document

## Introduction

This document outlines the requirements for a distributed fuel management system that enables centralized price management across multiple fuel stations. The system consists of three hierarchical levels: company headquarters for price setting, distribution centers for profit margin management, and individual fuel pumps for real-time price display and transaction processing. The system must handle network failures gracefully and maintain data consistency across distributed components.

## Requirements

### Requirement 1

**User Story:** As a company administrator, I want to set base fuel prices centrally, so that all distribution centers receive updated pricing information in real-time.

#### Acceptance Criteria

1. WHEN the administrator updates a fuel price THEN the system SHALL propagate the price to all connected distribution centers within 5 seconds
2. WHEN a distribution center is offline THEN the system SHALL queue price updates for delivery when connectivity is restored
3. IF the administrator sets a price for fuel types (93, 95, 97, Diesel, Kerosene) THEN the system SHALL validate the price is a positive number
4. WHEN price updates are sent THEN the system SHALL log all price change transactions with timestamp and administrator ID

### Requirement 2

**User Story:** As a distribution center operator, I want to configure profit margins for my station, so that fuel pump prices automatically reflect both base prices and local profit requirements.

#### Acceptance Criteria

1. WHEN the operator sets a profit margin percentage THEN the system SHALL calculate final prices as (base_price * (1 + margin_percentage))
2. WHEN base prices are updated from headquarters THEN the system SHALL automatically recalculate pump prices using the current margin
3. IF the operator changes the profit margin THEN the system SHALL update all pump prices immediately unless pumps are in active transaction
4. WHEN margin changes are made THEN the system SHALL store the change in the local database with timestamp

### Requirement 3

**User Story:** As a fuel pump system, I want to display current fuel prices in real-time, so that the automated sales simulation uses accurate pricing information.

#### Acceptance Criteria

1. WHEN the pump receives a price update THEN the system SHALL display the new prices immediately if no transaction is active
2. WHEN an automated transaction begins THEN the system SHALL lock current prices until the transaction completes
3. IF a price update arrives during an active transaction THEN the system SHALL queue the update for application after transaction completion
4. WHEN a transaction completes THEN the system SHALL send transaction data to the distribution center

### Requirement 4

**User Story:** As a system administrator, I want the system to handle network failures gracefully, so that fuel stations can continue operating during connectivity issues.

#### Acceptance Criteria

1. WHEN a distribution center loses connection to headquarters THEN the system SHALL continue operating with last known prices
2. WHEN connectivity is restored THEN the system SHALL synchronize all queued updates and transaction data
3. IF a fuel pump loses connection to its distribution center THEN the pump SHALL continue operating with last received prices
4. WHEN network partitions occur THEN the system SHALL maintain data consistency using conflict resolution strategies

### Requirement 5

**User Story:** As a distribution center operator, I want transaction data to be stored redundantly, so that no sales information is lost due to hardware failures.

#### Acceptance Criteria

1. WHEN a transaction is recorded THEN the system SHALL store the data in multiple SQLite database replicas
2. WHEN database replicas become inconsistent THEN the system SHALL implement conflict resolution based on timestamp and transaction ID
3. IF a database replica fails THEN the system SHALL continue operating with remaining replicas and rebuild failed replicas when possible
4. WHEN replicas are synchronized THEN the system SHALL verify data integrity using checksums

### Requirement 6

**User Story:** As a company administrator, I want to generate reports on fuel sales and pricing, so that I can make informed business decisions.

#### Acceptance Criteria

1. WHEN the administrator requests a sales report THEN the system SHALL aggregate transaction data from all distribution centers
2. WHEN generating reports THEN the system SHALL include fuel type, volume sold, revenue, and time period filters
3. IF some distribution centers are offline THEN the system SHALL generate reports with available data and indicate missing sources
4. WHEN reports are generated THEN the system SHALL export data in CSV and JSON formats

### Requirement 7

**User Story:** As a system operator, I want to configure network settings through a simple interface, so that I can easily deploy and maintain the distributed system.

#### Acceptance Criteria

1. WHEN configuring the system THEN the interface SHALL allow setting IP addresses and ports for each component
2. WHEN adding new fuel pumps THEN the system SHALL support dynamic registration with the distribution center
3. IF network configuration changes THEN the system SHALL validate connectivity before applying changes
4. WHEN deploying in containers THEN the system SHALL support both local and networked deployment scenarios

### Requirement 8

**User Story:** As a fuel pump system, I want to handle multiple fuel types correctly in automated transactions, so that the simulation accurately reflects real fuel station operations.

#### Acceptance Criteria

1. WHEN displaying prices THEN the system SHALL show current prices for all fuel types (93, 95, 97, Diesel, Kerosene)
2. WHEN the system generates an automated transaction THEN it SHALL lock the selected fuel type's price for the transaction duration
3. IF fuel inventory reaches zero THEN the system SHALL disable that fuel type from automated transactions and notify the distribution center
4. WHEN fuel is dispensed THEN the system SHALL update inventory levels and send transaction records to the distribution center

### Requirement 9

**User Story:** As a fuel pump system, I want to automatically simulate fuel sales transactions, so that I can demonstrate realistic fuel station operations without user interaction.

#### Acceptance Criteria

1. WHEN the pump is idle THEN the system SHALL automatically generate random fuel sale transactions at configurable intervals
2. WHEN generating a transaction THEN the system SHALL randomly select fuel type from available options (93, 95, 97, Diesel, Kerosene)
3. WHEN generating a transaction THEN the system SHALL randomly select fuel amount between 10-80 liters
4. IF the requested amount exceeds available inventory THEN the system SHALL adjust to maximum available amount

### Requirement 10

**User Story:** As a fuel pump system, I want to visually display the automated fuel dispensing process, so that operators can monitor the simulated sales activity.

#### Acceptance Criteria

1. WHEN an automated transaction begins THEN the system SHALL display a progress bar showing current dispensing percentage
2. WHEN fuel is being dispensed THEN the system SHALL simulate realistic dispensing time based on fuel amount (approximately 30 liters per minute)
3. WHEN dispensing is in progress THEN the system SHALL update the progress bar in real-time showing liters dispensed vs total requested
4. WHEN dispensing completes THEN the system SHALL display transaction summary with fuel type, total liters and cost
5. WHEN displaying progress THEN the system SHALL use a visual progress bar library for clear operator feedback
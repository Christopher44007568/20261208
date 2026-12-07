// Raised when a record cannot be processed yet because an upstream dependency
// is missing (e.g. worker-create has not been observed, task not registered).
// Importers move such records into the recoverable queue and retry later.
export class AuditDependencyError extends Error {
  constructor(message, details = {}) {
    super(message);
    this.name = 'AuditDependencyError';
    this.code = 'AUDIT_DEPENDENCY_MISSING';
    this.recoverable = true;
    this.details = details;
  }
}

// Raised when a record is structurally incomplete or invalid. No success value
// may be fabricated: the record is rejected and reported, never silently fixed.
export class AuditValidationError extends Error {
  constructor(message, details = {}) {
    super(message);
    this.name = 'AuditValidationError';
    this.code = 'AUDIT_VALIDATION_FAILED';
    this.recoverable = false;
    this.details = details;
  }
}

export function missingFields(record, required) {
  const missing = [];
  for (const field of required) {
    const value = record?.[field];
    if (value === undefined || value === null || value === '') {
      missing.push(field);
    }
  }
  return missing;
}

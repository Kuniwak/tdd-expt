// Exact marginal likelihood of the primary model (formal-plan.md 2.1, DR-088):
//
//   y_{r,k} = X beta + v_{p(r)} + u0_r + u1_r l_k + e_{r,k},
//
// v_p ~ N(0, sv^2) for the pair, (u0_r, u1_r) ~ N(0, [su0^2, rho su0 su1; .,
// su1^2]) for the trial, and e_{r,.} a stationary AR(1) process over
// consecutive stages with marginal variance se^2 and coefficient phi.
//
// Observations of a pair are jointly normal with covariance V. A trial's last
// observation may be right-censored: its y holds the lower bound. With o the
// observed and c the censored observations of a pair (at most two, one per
// trial), the pair's likelihood is
//
//   f(y_o) * P(Y_c > y_c | Y_o = y_o),
//
// where the conditional law of Y_c is normal. Everything is written in closed
// form, so the likelihood is exact: no random effects are integrated by the
// Laplace approximation. The two-dimensional upper orthant probability is a
// one-dimensional integral computed by Gauss-Legendre quadrature to machine
// precision.
//
// Flags drop components in the order of formal-plan.md 2.1 when the full
// model does not converge.
#include <TMB.hpp>

template <class Type>
Type log_upper_1(Type a) {  // log P(Z > a)
  return log(pnorm(-a));
}

// log P(Z1 > a1, Z2 > a2) for standard normals with correlation rho:
// the integral over x in (a1, inf) of phi(x) Phi((rho x - a2) / sqrt(1 - rho^2)),
// with x = a1 + u / (1 - u) for u in (0, 1). With 64 nodes the quadrature error
// is below 1e-12 relative in the checks of validate.R.
template <class Type>
Type log_upper_2(Type a1, Type a2, Type rho, const vector<Type> &gx, const vector<Type> &gw) {
  Type s = sqrt(Type(1) - rho * rho);
  Type sum = 0;
  for (int i = 0; i < gx.size(); i++) {
    Type u = gx(i);
    Type x = a1 + u / (Type(1) - u);
    Type jac = Type(1) / ((Type(1) - u) * (Type(1) - u));
    sum += gw(i) * jac * dnorm(x, Type(0), Type(1), false) * pnorm((rho * x - a2) / s);
  }
  return log(sum);
}

template <class Type>
Type objective_function<Type>::operator()() {
  DATA_VECTOR(y);           // log cost; for a censored observation, its lower bound
  DATA_IVECTOR(cens);       // 1 when right-censored
  DATA_MATRIX(X);           // fixed-effect design
  DATA_VECTOR(l);           // centred log stage
  DATA_IVECTOR(stage);      // stage number, for the AR(1) lag
  DATA_IVECTOR(trial);      // trial index (0-based), constant within a trial
  DATA_IVECTOR(pair_start); // first observation of each pair (rows sorted by pair, trial, stage)
  DATA_IVECTOR(pair_len);
  DATA_VECTOR(gl_x);        // Gauss-Legendre nodes on [0, 1]
  DATA_VECTOR(gl_w);        // and weights
  DATA_INTEGER(use_ar);
  DATA_INTEGER(use_slope);
  DATA_INTEGER(use_pair);
  DATA_INTEGER(use_int);

  PARAMETER_VECTOR(beta);
  PARAMETER(log_sv);
  PARAMETER(log_su0);
  PARAMETER(log_su1);
  PARAMETER(z_rho);
  PARAMETER(log_se);
  PARAMETER(z_phi);

  Type sv2 = use_pair ? exp(2 * log_sv) : Type(0);
  Type su0 = use_int ? exp(log_su0) : Type(0);
  Type su1 = use_slope ? exp(log_su1) : Type(0);
  Type rho = (use_int && use_slope) ? tanh(z_rho) : Type(0);
  Type se2 = exp(2 * log_se);
  Type phi = use_ar ? tanh(z_phi) : Type(0);

  vector<Type> mu = X * beta;
  Type nll = 0;

  for (int p = 0; p < pair_start.size(); p++) {
    int s0 = pair_start(p), m = pair_len(p);
    matrix<Type> V(m, m);
    for (int i = 0; i < m; i++) {
      for (int j = 0; j < m; j++) {
        int a = s0 + i, b = s0 + j;
        Type v = sv2;
        if (trial(a) == trial(b)) {
          v += su0 * su0 + rho * su0 * su1 * (l(a) + l(b)) + su1 * su1 * l(a) * l(b);
          int lag = std::abs(int(stage(a)) - int(stage(b)));
          if (use_ar) {
            v += se2 * pow(phi, Type(lag));
          } else if (lag == 0) {
            v += se2;
          }
        }
        V(i, j) = v;
      }
    }
    // Split into observed (o) and censored (c) positions.
    std::vector<int> o, c;
    for (int i = 0; i < m; i++) {
      if (cens(s0 + i)) c.push_back(i); else o.push_back(i);
    }
    int no = o.size(), nc = c.size();
    if (nc > 2) error("at most two censored observations per pair");
    matrix<Type> Voo(no, no);
    vector<Type> ro(no);
    for (int i = 0; i < no; i++) {
      ro(i) = y(s0 + o[i]) - mu(s0 + o[i]);
      for (int j = 0; j < no; j++) Voo(i, j) = V(o[i], o[j]);
    }
    if (no > 0) {
      density::MVNORM_t<Type> dens(Voo);
      nll += dens(ro);
    }
    if (nc == 0) continue;
    // Conditional law of the censored observations given the observed ones.
    matrix<Type> Vco(nc, no), Vcc(nc, nc);
    vector<Type> mc(nc), bound(nc);
    for (int i = 0; i < nc; i++) {
      mc(i) = mu(s0 + c[i]);
      bound(i) = y(s0 + c[i]);
      for (int j = 0; j < no; j++) Vco(i, j) = V(c[i], o[j]);
      for (int j = 0; j < nc; j++) Vcc(i, j) = V(c[i], c[j]);
    }
    if (no > 0) {
      matrix<Type> Voo_inv = atomic::matinv(Voo);
      matrix<Type> K = Vco * Voo_inv;
      vector<Type> shift = K * ro;
      mc = mc + shift;
      Vcc = Vcc - K * Vco.transpose();
    }
    if (nc == 1) {
      nll -= log_upper_1((bound(0) - mc(0)) / sqrt(Vcc(0, 0)));
    } else {
      Type sd1 = sqrt(Vcc(0, 0)), sd2 = sqrt(Vcc(1, 1));
      nll -= log_upper_2((bound(0) - mc(0)) / sd1, (bound(1) - mc(1)) / sd2, Vcc(0, 1) / (sd1 * sd2), gl_x, gl_w);
    }
  }
  return nll;
}

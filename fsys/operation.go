package fsys

import "context"

// Operation is what a person sees as one operation, however many calls it takes.
type Operation struct{ over context.Context }

// After runs f once the operation has ended.
func (o *Operation) After(f func()) { context.AfterFunc(o.over, f) }

type (
	operationKey struct{}
	quietKey     struct{}
	rightsKey    struct{}
	nameOnlyKey  struct{}
)

type rights uint8

const (
	own rights = iota + 1
	root
)

// AsOne makes all calls with the returned context one operation, until end. A way that has to ask the person for more
// rights then asks once for all of them. Within an operation it changes nothing.
func AsOne(ctx context.Context) (one context.Context, end func()) {
	if OperationOf(ctx) != nil {
		return ctx, func() {}
	}
	over, end := context.WithCancel(context.Background())
	return context.WithValue(ctx, operationKey{}, &Operation{over}), end
}

// OperationOf returns the operation ctx belongs to, or nil. It is for the implementations, as IsQuiet, WithOwnRights,
// WithRoot and WithNameOnly are.
func OperationOf(ctx context.Context) *Operation {
	o, _ := ctx.Value(operationKey{}).(*Operation)
	return o
}

// Quiet marks calls that nobody has asked for, such as those of a preview. A way asks no question for them, and where
// that leaves no way at all they fail with ErrUnasked.
func Quiet(ctx context.Context) context.Context { return context.WithValue(ctx, quietKey{}, true) }

// IsQuiet reports whether ctx comes from Quiet.
func IsQuiet(ctx context.Context) bool { return ctx.Value(quietKey{}) != nil }

// OwnRights keeps calls to the rights of the user, also while a way has more. It is for work that goes with commands
// which never have more, such as a search. A way that has only the rights of root, see Rooted, fails calls on files with
// ErrUnsupported rather than making them with those.
func OwnRights(ctx context.Context) context.Context {
	return context.WithValue(ctx, rightsKey{}, own)
}

// WithOwnRights reports whether ctx comes from OwnRights.
func WithOwnRights(ctx context.Context) bool { return ctx.Value(rightsKey{}) == own }

// AsRoot makes calls use the rights of root at once, where a way offers CanRoot. A way that could have them, but not for
// this user or in this session, fails with the reason. Other ways take no notice, also a Rooted one, which uses them
// anyway. Of OwnRights and AsRoot the inner one counts.
func AsRoot(ctx context.Context) context.Context { return context.WithValue(ctx, rightsKey{}, root) }

// WithRoot reports whether ctx comes from AsRoot.
func WithRoot(ctx context.Context) bool { return ctx.Value(rightsKey{}) == root }

// NameOnly lets a listing tell no more than Info.NameOnly says about the entries at paths, so that it need not ask their
// file system: a drive in the network that no longer answers would hold it up. A way may still ask. Paths are as the
// listing would join them.
func NameOnly(ctx context.Context, paths ...string) context.Context {
	all := make(map[string]bool, len(paths))
	for _, p := range paths {
		all[p] = true
	}
	return context.WithValue(ctx, nameOnlyKey{}, all)
}

// WithNameOnly reports whether ctx comes from NameOnly with path.
func WithNameOnly(ctx context.Context, path string) bool {
	all, _ := ctx.Value(nameOnlyKey{}).(map[string]bool)
	return all[path]
}
